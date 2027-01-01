import Flutter
import PDFKit
import PhotosUI
import UniformTypeIdentifiers
import Security
import UIKit
import UserNotifications

@main
@objc class AppDelegate: FlutterAppDelegate, FlutterImplicitEngineDelegate {
  private var channel: FlutterMethodChannel?

  func didInitializeImplicitFlutterEngine(_ bridge: FlutterImplicitEngineBridge) {
    GeneratedPluginRegistrant.register(with: bridge.pluginRegistry)
    let channel = FlutterMethodChannel(
      name: "link.agentmate.companion/private",
      binaryMessenger: bridge.applicationRegistrar.messenger()
    )
    channel.setMethodCallHandler { call, result in
      do {
        switch call.method {
        case "appInfo":
          let bundle = Bundle.main
          let device = UIDevice.current
          result([
            "version": bundle.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "",
            "build": bundle.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? "",
            "identifier": bundle.bundleIdentifier ?? "",
            "system": "\(device.systemName) \(device.systemVersion)",
            "device": device.model
          ])
        case "requestApprovalNotifications":
          UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound]) { _, error in
            DispatchQueue.main.async {
              result(error == nil ? nil : FlutterError(code: "NOTIFICATION_UNAVAILABLE", message: nil, details: nil))
            }
          }
        case "showApprovalNotification":
          guard let args = call.arguments as? [String: String],
                let id = args["id"], let title = args["title"], let body = args["body"]
          else { throw StoreError.unavailable }
          let notice = UNMutableNotificationContent()
          notice.title = title
          notice.body = body
          notice.sound = .default
          UNUserNotificationCenter.current().add(
            UNNotificationRequest(identifier: "codex-approval/" + id, content: notice, trigger: nil)
          ) { error in
            DispatchQueue.main.async {
              result(error == nil ? nil : FlutterError(code: "NOTIFICATION_UNAVAILABLE", message: nil, details: nil))
            }
          }
        case "openMessageLink":
          guard let address = call.arguments as? String,
                let url = URL(string: address),
                let host = url.host, !host.isEmpty,
                url.user == nil, url.password == nil,
                url.scheme == "http" || url.scheme == "https"
          else {
            result(FlutterError(code: "LINK_UNAVAILABLE", message: nil, details: nil))
            return
          }
          UIApplication.shared.open(url, options: [:]) { success in
            result(success ? nil : FlutterError(code: "LINK_UNAVAILABLE", message: nil, details: nil))
          }
        case "readState":
          result(try PrivateState.read())
        case "writeState":
          guard let value = call.arguments as? String else { throw StoreError.unavailable }
          try PrivateState.write(value)
          result(nil)
        case "scanPairingQR":
          PairingScanner.present(result, chinese: call.arguments as? Bool ?? true)
        case "pickAttachment":
          AttachmentPicker.present(photos: call.arguments as? Bool == true, result: result)
        case "renderAttachmentPdfPage":
          guard let args = call.arguments as? [String: Any],
                let bytes = (args["bytes"] as? FlutterStandardTypedData)?.data,
                !bytes.isEmpty, bytes.count <= 8 * 1024 * 1024,
                let index = args["page"] as? Int, index >= 0
          else { throw StoreError.unavailable }
          DispatchQueue.global(qos: .userInitiated).async {
            guard let document = PDFDocument(data: bytes), let page = document.page(at: index) else {
              DispatchQueue.main.async { result(FlutterError(code: "FILE_UNAVAILABLE", message: nil, details: nil)) }
              return
            }
            let box = page.bounds(for: .cropBox)
            let scale = 1600 / max(box.width, box.height, 1)
            let size = CGSize(width: max(1, box.width * scale), height: max(1, box.height * scale))
            let preview = page.thumbnail(of: size, for: .cropBox).jpegData(compressionQuality: 0.90)
            let count = document.pageCount
            DispatchQueue.main.async {
              guard let preview else { result(FlutterError(code: "FILE_UNAVAILABLE", message: nil, details: nil)); return }
              result(["count": count, "image": FlutterStandardTypedData(bytes: preview)])
            }
          }
        default:
          result(FlutterMethodNotImplemented)
        }
      } catch {
        result(FlutterError(code: "STORAGE_FAILED", message: nil, details: nil))
      }
    }
    self.channel = channel
  }
}

private enum StoreError: Error { case unavailable }

private enum PrivateState {
  private static var key: [String: Any] {
    [
      kSecClass as String: kSecClassGenericPassword,
      kSecAttrService as String: "app.cocoding.agentmate.device",
      kSecAttrAccount as String: "private-device-state-v1",
    ]
  }

  static func read() throws -> String? {
    var query = key
    query[kSecReturnData as String] = true
    query[kSecMatchLimit as String] = kSecMatchLimitOne
    var value: CFTypeRef?
    let status = SecItemCopyMatching(query as CFDictionary, &value)
    if status == errSecItemNotFound { return nil }
    guard status == errSecSuccess, let data = value as? Data,
      let text = String(data: data, encoding: .utf8)
    else { throw StoreError.unavailable }
    return text
  }

  static func write(_ value: String) throws {
    let data = Data(value.utf8)
    let properties: [String: Any] = [kSecValueData as String: data]
    let update = SecItemUpdate(key as CFDictionary, properties as CFDictionary)
    if update == errSecSuccess { return }
    guard update == errSecItemNotFound else { throw StoreError.unavailable }
    var item = key
    item[kSecValueData as String] = data
    item[kSecAttrAccessible as String] = kSecAttrAccessibleWhenUnlockedThisDeviceOnly
    guard SecItemAdd(item as CFDictionary, nil) == errSecSuccess else {
      throw StoreError.unavailable
    }
  }

  static func delete() throws {
    let status = SecItemDelete(key as CFDictionary)
    guard status == errSecSuccess || status == errSecItemNotFound else {
      throw StoreError.unavailable
    }
  }
}


private final class AttachmentPicker: NSObject, PHPickerViewControllerDelegate,
  UIDocumentPickerDelegate, UIAdaptivePresentationControllerDelegate
{
  private static var active: AttachmentPicker?
  private var result: FlutterResult?
  private static let limit = 8 * 1024 * 1024

  static func present(photos: Bool, result: @escaping FlutterResult) {
    let presenter = UIApplication.shared.connectedScenes
      .compactMap { $0 as? UIWindowScene }
      .first { $0.activationState == .foregroundActive }?
      .windows.first(where: { $0.isKeyWindow })?.rootViewController
    guard let presenter, presenter.presentedViewController == nil, active == nil else {
      result(FlutterError(code: "ATTACHMENT_UNAVAILABLE", message: nil, details: nil))
      return
    }
    let delegate = AttachmentPicker()
    delegate.result = result
    active = delegate
    let picker: UIViewController
    if photos {
      var configuration = PHPickerConfiguration()
      configuration.filter = .images
      configuration.selectionLimit = 1
      configuration.preferredAssetRepresentationMode = .compatible
      let selected = PHPickerViewController(configuration: configuration)
      selected.delegate = delegate
      picker = selected
    } else {
      let selected = UIDocumentPickerViewController(forOpeningContentTypes: [.item], asCopy: true)
      selected.delegate = delegate
      picker = selected
    }
    presenter.present(picker, animated: true)
    picker.presentationController?.delegate = delegate
  }

  func picker(_ picker: PHPickerViewController, didFinishPicking results: [PHPickerResult]) {
    picker.dismiss(animated: true)
    guard let provider = results.first?.itemProvider,
      let type = provider.registeredTypeIdentifiers.first(where: {
        UTType($0)?.conforms(to: .image) == true
      })
    else { finish(results.isEmpty ? nil : error()); return }
    provider.loadFileRepresentation(forTypeIdentifier: type) { url, _ in
      guard let url else { self.finish(self.error()); return }
      let ext = url.pathExtension
      var name = provider.suggestedName ?? "照片"
      if !ext.isEmpty && !name.lowercased().hasSuffix("." + ext.lowercased()) {
        name += "." + ext
      }
      self.read(url, name: name)
    }
  }

  func documentPicker(_ controller: UIDocumentPickerViewController, didPickDocumentsAt urls: [URL]) {
    guard let url = urls.first else { finish(nil); return }
    DispatchQueue.global(qos: .userInitiated).async { self.read(url, name: url.lastPathComponent) }
  }

  func documentPickerWasCancelled(_ controller: UIDocumentPickerViewController) { finish(nil) }
  func presentationControllerDidDismiss(_ presentationController: UIPresentationController) { finish(nil) }

  private func read(_ url: URL, name: String) {
    let scoped = url.startAccessingSecurityScopedResource()
    defer { if scoped { url.stopAccessingSecurityScopedResource() } }
    do {
      let file = try FileHandle(forReadingFrom: url)
      defer { try? file.close() }
      let bytes = try file.read(upToCount: Self.limit + 1) ?? Data()
      guard !bytes.isEmpty, bytes.count <= Self.limit else {
        finish(FlutterError(code: "ATTACHMENT_SIZE", message: nil, details: nil))
        return
      }
      finish(["name": name, "bytes": FlutterStandardTypedData(bytes: bytes)])
    } catch {
      finish(self.error())
    }
  }

  private func error() -> FlutterError {
    FlutterError(code: "ATTACHMENT_UNAVAILABLE", message: nil, details: nil)
  }

  private func finish(_ value: Any?) {
    DispatchQueue.main.async {
      guard let result = self.result else { return }
      self.result = nil
      Self.active = nil
      result(value)
    }
  }
}

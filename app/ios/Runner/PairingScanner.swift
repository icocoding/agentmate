import AVFoundation
import Flutter
import UIKit

final class PairingScanner: UIViewController, AVCaptureMetadataOutputObjectsDelegate {
  private let capture = AVCaptureSession()
  private let captureQueue = DispatchQueue(label: "link.agentmate.pairing-camera")
  private lazy var preview = AVCaptureVideoPreviewLayer(session: capture)
  private var completion: FlutterResult?
  private var chinese = true

  static func present(_ result: @escaping FlutterResult, chinese: Bool) {
    DispatchQueue.main.async {
      switch AVCaptureDevice.authorizationStatus(for: .video) {
      case .authorized:
        show(result, chinese: chinese)
      case .notDetermined:
        AVCaptureDevice.requestAccess(for: .video) { allowed in
          DispatchQueue.main.async {
            if allowed { show(result, chinese: chinese) } else { result(failure) }
          }
        }
      default:
        result(failure)
      }
    }
  }

  private static var failure: FlutterError {
    FlutterError(code: "QR_SCAN_FAILED", message: nil, details: nil)
  }

  private static func show(_ result: @escaping FlutterResult, chinese: Bool) {
    let root = UIApplication.shared.connectedScenes
      .compactMap { $0 as? UIWindowScene }
      .first { $0.activationState == .foregroundActive }?
      .windows.first(where: { $0.isKeyWindow })?.rootViewController
    guard let root, root.presentedViewController == nil else {
      result(failure)
      return
    }
    let scanner = PairingScanner()
    scanner.chinese = chinese
    scanner.completion = result
    scanner.modalPresentationStyle = .fullScreen
    root.present(scanner, animated: true)
  }

  override func viewDidLoad() {
    super.viewDidLoad()
    view.backgroundColor = .black
    preview.videoGravity = .resizeAspectFill
    view.layer.addSublayer(preview)

    let overlay = UIColor(red: 0.067, green: 0.098, blue: 0.137, alpha: 0.78)
    var config = UIButton.Configuration.filled()
    config.title = chinese ? "取消" : "Cancel"
    config.image = UIImage(systemName: "xmark")
    config.imagePadding = 7
    config.baseBackgroundColor = overlay
    config.baseForegroundColor = .white
    config.cornerStyle = .capsule
    config.contentInsets = NSDirectionalEdgeInsets(top: 11, leading: 16, bottom: 11, trailing: 16)
    let cancel = UIButton(configuration: config)
    cancel.addTarget(self, action: #selector(cancelScan), for: .touchUpInside)
    let instructions = UILabel()
    instructions.text = chinese ? "扫描 Agma 二维码" : "Scan Agma QR code"
    instructions.textColor = .white
    instructions.textAlignment = .center
    instructions.numberOfLines = 0
    instructions.font = .preferredFont(forTextStyle: .headline)
    instructions.adjustsFontForContentSizeCategory = true
    let banner = UIView()
    banner.backgroundColor = overlay
    banner.layer.cornerRadius = 22
    banner.layer.cornerCurve = .continuous
    banner.addSubview(instructions)
    instructions.translatesAutoresizingMaskIntoConstraints = false
    for element in [cancel, banner] {
      element.translatesAutoresizingMaskIntoConstraints = false
      view.addSubview(element)
    }
    let safe = view.safeAreaLayoutGuide
    NSLayoutConstraint.activate([
      cancel.topAnchor.constraint(equalTo: safe.topAnchor, constant: 16),
      cancel.leadingAnchor.constraint(equalTo: safe.leadingAnchor, constant: 20),
      cancel.heightAnchor.constraint(greaterThanOrEqualToConstant: 48),
      banner.centerXAnchor.constraint(equalTo: safe.centerXAnchor),
      banner.leadingAnchor.constraint(greaterThanOrEqualTo: safe.leadingAnchor, constant: 20),
      banner.trailingAnchor.constraint(lessThanOrEqualTo: safe.trailingAnchor, constant: -20),
      banner.bottomAnchor.constraint(equalTo: safe.bottomAnchor, constant: -24),
      instructions.leadingAnchor.constraint(equalTo: banner.leadingAnchor, constant: 20),
      instructions.trailingAnchor.constraint(equalTo: banner.trailingAnchor, constant: -20),
      instructions.topAnchor.constraint(equalTo: banner.topAnchor, constant: 12),
      instructions.bottomAnchor.constraint(equalTo: banner.bottomAnchor, constant: -12),
    ])
  }

  override func viewDidAppear(_ animated: Bool) {
    super.viewDidAppear(animated)
    captureQueue.async { [weak self] in self?.startCapture() }
  }

  override func viewDidLayoutSubviews() {
    super.viewDidLayoutSubviews()
    preview.frame = view.bounds
  }

  private func startCapture() {
    guard let camera = AVCaptureDevice.default(.builtInWideAngleCamera, for: .video, position: .back),
      let input = try? AVCaptureDeviceInput(device: camera), capture.canAddInput(input)
    else {
      DispatchQueue.main.async { [weak self] in self?.finish(Self.failure) }
      return
    }
    let output = AVCaptureMetadataOutput()
    capture.beginConfiguration()
    capture.addInput(input)
    guard capture.canAddOutput(output) else {
      capture.commitConfiguration()
      DispatchQueue.main.async { [weak self] in self?.finish(Self.failure) }
      return
    }
    capture.addOutput(output)
    output.setMetadataObjectsDelegate(self, queue: .main)
    output.metadataObjectTypes = [.qr]
    capture.commitConfiguration()
    capture.startRunning()
  }

  func metadataOutput(
    _ output: AVCaptureMetadataOutput, didOutput metadataObjects: [AVMetadataObject],
    from connection: AVCaptureConnection
  ) {
    let values = metadataObjects.compactMap {
      ($0 as? AVMetadataMachineReadableCodeObject)?.stringValue
    }
    if let matching = values.first(where: {
      $0.hasPrefix("agma-lan://v1?")
    }) {
      finish(matching)
    }
  }

  @objc private func cancelScan() { finish(nil) }

  private func finish(_ value: Any?) {
    guard let completion else { return }
    self.completion = nil
    captureQueue.async { [capture] in
      if capture.isRunning { capture.stopRunning() }
    }
    dismiss(animated: true) { completion(value) }
  }
}

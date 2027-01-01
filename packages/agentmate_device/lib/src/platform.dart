import 'dart:io';

import 'package:agentmate_sessions/agentmate_sessions.dart';
import 'package:agentmate_sessions/ui/language.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:mobile_scanner/mobile_scanner.dart';

abstract interface class DevicePlatform {
  Future<String?> readState();
  Future<void> writeState(String data);
  Future<String?> scanPairingQR();
  Future<void> openMessageLink(Uri url);
  Future<DraftAttachment?> pickAttachment({required bool photo});
}

class NativeDevicePlatform implements DevicePlatform {
  const NativeDevicePlatform(this.navigator);
  final GlobalKey<NavigatorState> navigator;
  static const channel = MethodChannel('link.agentmate.companion/private');

  Future<T?> _invoke<T>(String method, String code, [Object? args]) async {
    try {
      return await channel.invokeMethod<T>(method, args);
    } on PlatformException {
      throw SessionFailure(code);
    } on MissingPluginException {
      throw SessionFailure(code);
    }
  }

  @override
  Future<String?> readState() => _invoke<String>('readState', 'STORAGE_FAILED');

  @override
  Future<void> writeState(String data) async =>
      _invoke<void>('writeState', 'STORAGE_FAILED', data);

  @override
  Future<void> openMessageLink(Uri url) async =>
      _invoke<void>('openMessageLink', 'LINK_UNAVAILABLE', url.toString());

  @override
  Future<DraftAttachment?> pickAttachment({required bool photo}) async {
    try {
      final picked = await channel.invokeMapMethod<String, dynamic>(
        'pickAttachment',
        photo,
      );
      return picked == null ? null : DraftAttachment.parse(picked);
    } on PlatformException catch (error) {
      throw SessionFailure(
        error.code == 'ATTACHMENT_SIZE' ? error.code : 'ATTACHMENT_UNAVAILABLE',
      );
    } on MissingPluginException {
      throw const SessionFailure('ATTACHMENT_UNAVAILABLE');
    }
  }

  @override
  Future<String?> scanPairingQR() async {
    if (!Platform.isAndroid) {
      final context = navigator.currentContext;
      return _invoke<String>(
        'scanPairingQR',
        'QR_SCAN_FAILED',
        context?.agmaUsesChinese ?? true,
      );
    }
    final state = navigator.currentState;
    if (state == null) throw const SessionFailure('QR_SCAN_FAILED');
    return state.push<String>(
      MaterialPageRoute(builder: (_) => const _Scanner()),
    );
  }
}

class _Scanner extends StatefulWidget {
  const _Scanner();
  @override
  State<_Scanner> createState() => _ScannerState();
}

class _ScannerState extends State<_Scanner> {
  final controller = MobileScannerController(formats: [BarcodeFormat.qrCode]);
  bool finished = false;

  @override
  void dispose() {
    controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    backgroundColor: Colors.black,
    body: Stack(
      fit: StackFit.expand,
      children: [
        MobileScanner(
          controller: controller,
          errorBuilder: (context, _) => Center(
            child: Padding(
              padding: const EdgeInsets.all(24),
              child: Text(
                context.agmaText(
                  '无法使用相机。请检查相机权限。',
                  'Could not use the camera. Check camera permission.',
                ),
                textAlign: TextAlign.center,
                style: const TextStyle(color: Colors.white),
              ),
            ),
          ),
          onDetect: (capture) {
            if (finished || !mounted) return;
            for (final barcode in capture.barcodes) {
              final value = barcode.rawValue;
              if (value == null || !value.startsWith('agma-lan://v1?'))
                continue;
              finished = true;
              Navigator.of(context).pop(value);
              break;
            }
          },
        ),
        SafeArea(
          minimum: const EdgeInsets.fromLTRB(20, 16, 20, 24),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              FilledButton.icon(
                onPressed: () => Navigator.of(context).pop(),
                style: FilledButton.styleFrom(
                  foregroundColor: Colors.white,
                  backgroundColor: const Color(0xbd111923),
                  minimumSize: const Size(0, 48),
                  padding: const EdgeInsets.symmetric(horizontal: 16),
                ),
                icon: const Icon(Icons.close_rounded, size: 20),
                label: Text(context.agmaText('取消', 'Cancel')),
              ),
              const Spacer(),
              Align(
                alignment: Alignment.center,
                child: DecoratedBox(
                  decoration: BoxDecoration(
                    color: const Color(0xbd111923),
                    borderRadius: BorderRadius.circular(22),
                  ),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 20,
                      vertical: 12,
                    ),
                    child: Text(
                      context.agmaText('扫描 Agma 二维码', 'Scan Agma QR code'),
                      textAlign: TextAlign.center,
                      style: const TextStyle(
                        color: Colors.white,
                        fontSize: 16,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                  ),
                ),
              ),
            ],
          ),
        ),
      ],
    ),
  );
}

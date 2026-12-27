import 'package:flutter/material.dart';

import 'glass.dart';

import 'language.dart';
import 'lists.dart';
import 'session_pages.dart';

class LanPairGuide extends StatelessWidget {
  const LanPairGuide({
    super.key,
    required this.busy,
    required this.scan,
    this.paste,
    this.verification,
    this.error,
    this.installHelp,
  });

  final bool busy;
  final VoidCallback scan;
  final VoidCallback? paste;
  final String? verification;
  final Widget? error;

  /// Opens setup instructions for people who have not installed Agma Proxy.
  final VoidCallback? installHelp;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final waiting = verification != null;
    return Scaffold(
      appBar: AppBar(
        flexibleSpace: const AgmaToolbarSurface(),
        title: Text(context.agmaText('连接电脑', 'Connect computer')),
      ),
      body: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 520),
          child: ListView(
            padding: const EdgeInsets.fromLTRB(20, 16, 20, 12),
            children: [
              const Align(
                alignment: AlignmentDirectional.centerStart,
                child: ConnectionGlyph(Icons.lan_outlined),
              ),
              const SizedBox(height: 14),
              Text(
                context.agmaText(
                  '连接电脑上的 Agma Proxy',
                  'Connect to Agma Proxy on your computer',
                ),
                style: theme.textTheme.titleLarge,
              ),
              const SizedBox(height: 8),
              Text(
                context.agmaText(
                  '手机和电脑连在同一个网络时，扫描电脑上的二维码即可连接。不需要 Agma 账号。配对后可以打开电脑授权的项目和会话。',
                  'When the phone and computer are on the same network, scan the QR code on the computer. No Agma account is needed. After pairing you can open the projects and conversations the computer shares.',
                ),
                style: theme.textTheme.bodyMedium?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
              const SizedBox(height: 20),
              _PairStep(
                number: '1',
                title: context.agmaText(
                  '在电脑上生成二维码',
                  'Generate a QR code on your computer',
                ),
                body: context.agmaText(
                  '打开电脑上的 Agma 本机控制台，点「生成配对二维码」。',
                  'Open the Agma console on your computer and choose Generate pairing QR code.',
                ),
              ),
              const SizedBox(height: 10),
              _PairStep(
                number: '2',
                title: context.agmaText(
                  '扫码后在电脑上确认',
                  'Confirm the code on your computer',
                ),
                body: context.agmaText(
                  '手机出现六位配对码后，在 90 秒内到电脑上输入并确认。',
                  'When the phone shows a 6-digit code, enter it on the computer within 90 seconds.',
                ),
              ),
              if (installHelp case final help?)
                Align(
                  alignment: AlignmentDirectional.centerStart,
                  child: TextButton.icon(
                    onPressed: help,
                    icon: const Icon(Icons.open_in_new_rounded, size: 18),
                    label: Text(
                      context.agmaText(
                        '还没有安装 Agma Proxy？查看安装说明',
                        'No Agma Proxy yet? See setup instructions',
                      ),
                    ),
                  ),
                ),
              ?error,
            ],
          ),
        ),
      ),
      bottomNavigationBar: SafeArea(
        minimum: const EdgeInsets.fromLTRB(20, 8, 20, 16),
        child: Align(
          alignment: Alignment.center,
          heightFactor: 1,
          child: SizedBox(
            width: 480,
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if (verification case final code?)
                  Card.filled(
                    margin: const EdgeInsets.only(bottom: 12),
                    child: Padding(
                      padding: const EdgeInsets.symmetric(
                        vertical: 16,
                        horizontal: 20,
                      ),
                      child: Semantics(
                        liveRegion: true,
                        child: Column(
                          children: [
                            Text(
                              context.agmaText(
                                '在电脑上输入并确认这个配对码',
                                'Enter and confirm this code on your computer',
                              ),
                              textAlign: TextAlign.center,
                            ),
                            const SizedBox(height: 8),
                            SelectableText(
                              code,
                              textAlign: TextAlign.center,
                              style: theme.textTheme.displaySmall?.copyWith(
                                letterSpacing: 6,
                                fontFeatures: const [
                                  FontFeature.tabularFigures(),
                                ],
                              ),
                            ),
                            const SizedBox(height: 8),
                            Text(
                              context.agmaText(
                                '请在 90 秒内完成确认。过期后请在电脑上重新生成二维码。',
                                'Confirm within 90 seconds. If it expires, generate a new QR code on the computer.',
                              ),
                              textAlign: TextAlign.center,
                              style: theme.textTheme.bodySmall?.copyWith(
                                color: theme.colorScheme.onSurfaceVariant,
                              ),
                            ),
                          ],
                        ),
                      ),
                    ),
                  ),
                FilledButton.icon(
                  onPressed: busy ? null : scan,
                  icon: const Icon(Icons.qr_code_scanner_rounded),
                  label: Text(
                    waiting
                        ? context.agmaText(
                            '等待电脑确认配对码…',
                            'Waiting for confirmation on the computer…',
                          )
                        : busy
                        ? context.agmaText(
                            '正在连接电脑…',
                            'Connecting to the computer…',
                          )
                        : context.agmaText('扫描二维码', 'Scan QR code'),
                  ),
                ),
                if (paste != null)
                  TextButton(
                    onPressed: busy ? null : paste,
                    child: Text(
                      context.agmaText('粘贴配对链接', 'Paste pairing link'),
                    ),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _PairStep extends StatelessWidget {
  const _PairStep({
    required this.number,
    required this.title,
    required this.body,
  });

  final String number, title, body;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        CircleAvatar(
          radius: 14,
          backgroundColor: theme.colorScheme.primaryContainer,
          foregroundColor: theme.colorScheme.onPrimaryContainer,
          child: Text(number, style: theme.textTheme.labelLarge),
        ),
        const SizedBox(width: 12),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(title, style: theme.textTheme.titleSmall),
              const SizedBox(height: 2),
              Text(
                body,
                style: theme.textTheme.bodySmall?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

class PairingErrorNotice extends StatelessWidget {
  const PairingErrorNotice({super.key, required this.text, this.onRetry});

  final String text;
  final VoidCallback? onRetry;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(top: 12),
    child: DirectoryNotice(text: text, onRetry: onRetry),
  );
}

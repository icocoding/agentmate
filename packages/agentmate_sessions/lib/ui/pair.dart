import 'package:flutter/material.dart';

import 'lists.dart';
import 'language.dart';

class LanPairGuide extends StatelessWidget {
  const LanPairGuide({
    super.key,
    required this.busy,
    required this.scan,
    this.paste,
    this.verification,
    this.error,
  });

  final bool busy;
  final VoidCallback scan;
  final VoidCallback? paste;
  final String? verification;
  final Widget? error;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(context.agmaText('直连模式', 'Direct Connect'))),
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
                  '手机能访问电脑的局域网地址或公网 IPv4 时，扫码即可通过 HTTPS 连接本机 Proxy，无需 Agma 账号。配对后可访问 Proxy 授权的项目和会话。',
                  'When your phone can reach your computer’s LAN address or public IPv4 address, scan the QR code to connect to Agma Proxy over HTTPS. You can access the projects and conversations shared by the Proxy without an Agma account.',
                ),
                style: theme.textTheme.bodyMedium?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
              const SizedBox(height: 20),
              Card.outlined(
                margin: EdgeInsets.zero,
                child: Column(
                  children: [
                    ListTile(
                      leading: Icon(Icons.lan_outlined),
                      title: Text(
                        context.agmaText(
                          '在电脑上生成直连二维码',
                          'Generate a pairing QR code on your computer',
                        ),
                      ),
                      subtitle: Text(
                        context.agmaText(
                          '在 Agma Proxy 启用直连，再打开电脑上的直连配对管理页。',
                          'Enable Direct Connect in Agma Proxy, then open pairing on your computer.',
                        ),
                      ),
                    ),
                    Divider(indent: 16, endIndent: 16),
                    ListTile(
                      leading: Icon(Icons.check_circle_outline_rounded),
                      title: Text(
                        context.agmaText(
                          '核对配对码并在电脑上确认',
                          'Verify the pairing code on your computer',
                        ),
                      ),
                      subtitle: Text(
                        context.agmaText(
                          '确认后，这台手机可以直接访问已授权的会话。',
                          'After you confirm, this phone can open authorized conversations directly.',
                        ),
                      ),
                    ),
                  ],
                ),
              ),
              if (verification case final code?)
                Padding(
                  padding: const EdgeInsets.only(top: 16),
                  child: Text(
                    (context.agmaUsesChinese
                        ? '请在电脑上核对配对码 $code'
                        : 'Verify pairing code $code on your computer'),
                    style: theme.textTheme.titleMedium,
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
                FilledButton.icon(
                  onPressed: busy ? null : scan,
                  icon: const Icon(Icons.qr_code_scanner_rounded),
                  label: Text(
                    busy
                        ? context.agmaText(
                            '正在读取连接信息…',
                            'Loading connection details…',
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

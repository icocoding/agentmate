import 'dart:io';

import 'package:flutter/material.dart';

import 'overlays.dart';

import 'glass.dart';

import 'package:flutter/services.dart';

import '../agentmate_sessions.dart';
import 'language.dart';

/// An entry is registered by the screen that owns its action.
class AgmaMenuItem {
  const AgmaMenuItem({
    required this.icon,
    required this.title,
    required this.onSelected,
  });

  final IconData icon;
  final String title;
  final VoidCallback onSelected;
}

class AgmaAppMenu extends StatefulWidget {
  const AgmaAppMenu({
    super.key,
    required this.title,
    required this.logo,
    required this.openLink,
    required this.connection,
    this.externalLink,
    this.privacyPolicy,
    this.deviceLabel,
    this.license,
    this.items = const [],
  });

  final String title;
  final Widget logo;
  final Future<void> Function(Uri) openLink;
  final String connection;
  final ({IconData icon, String title, Uri uri})? externalLink;
  final Uri? privacyPolicy;
  final String? deviceLabel;

  /// Shown on the About page, e.g. the open source license name.
  final String? license;
  final List<AgmaMenuItem> items;

  @override
  State<AgmaAppMenu> createState() => _AgmaAppMenuState();
}

class _AgmaAppMenuState extends State<AgmaAppMenu> {
  static const _developer = String.fromEnvironment('AGENTMATE_DEVELOPER');
  late final Future<Map<String, String>> _info = _readInfo();

  Future<Map<String, String>> _readInfo() async {
    const channel = MethodChannel('link.agentmate.companion/private');
    try {
      final values =
          await channel.invokeMapMethod<String, String>('appInfo') ?? const {};
      return Map<String, String>.fromEntries(
        values.entries.where((entry) => entry.value.trim().isNotEmpty),
      );
    } on PlatformException {
      return const {};
    } on MissingPluginException {
      return const {};
    }
  }

  void _showDetails({required bool system}) {
    final navigator = Navigator.of(context);
    final connection = widget.connection;
    final label = widget.deviceLabel;
    final info = _info;
    final openLink = widget.openLink;
    final appTitle = widget.title;
    final logo = widget.logo;
    final license = widget.license;
    final externalLink = widget.externalLink;
    navigator.push<void>(
      MaterialPageRoute(
        builder: (context) => Scaffold(
          appBar: AppBar(
            flexibleSpace: const AgmaToolbarSurface(),
            title: Text(
              system
                  ? context.agmaText('系统信息', 'System information')
                  : context.agmaText('关于 $appTitle', 'About $appTitle'),
            ),
          ),
          body: FutureBuilder<Map<String, String>>(
            future: info,
            builder: (context, snapshot) {
              final values = snapshot.data ?? const <String, String>{};
              String field(String key) =>
                  values[key] ??
                  (snapshot.hasData
                      ? context.agmaText('未获取', 'Unavailable')
                      : context.agmaText('读取中…', 'Loading…'));
              final summary = [
                '$appTitle ${field('version')} (${field('build')})',
                '${values['system'] ?? Platform.operatingSystem} · ${field('device')}',
                field('identifier'),
                connection,
                ?label,
              ].join('\n');
              return ListView(
                children: [
                  if (!system)
                    Padding(
                      padding: const EdgeInsets.fromLTRB(16, 24, 16, 8),
                      child: Row(
                        children: [
                          logo,
                          const SizedBox(width: 12),
                          Text(
                            appTitle,
                            style: Theme.of(context).textTheme.titleLarge,
                          ),
                        ],
                      ),
                    ),
                  if (system) ...[
                    _detail(
                      context.agmaText('操作系统', 'Operating system'),
                      values['system'] ?? Platform.operatingSystem,
                    ),
                    _detail(
                      context.agmaText('设备型号', 'Device model'),
                      field('device'),
                    ),
                    _detail(
                      context.agmaText('应用标识', 'App ID'),
                      field('identifier'),
                    ),
                    _detail(
                      context.agmaText('当前连接', 'Current connection'),
                      connection,
                    ),
                    if (label case final label?)
                      _detail(
                        context.agmaText('连接设备', 'Connected device'),
                        label,
                      ),
                  ],
                  _detail(context.agmaText('版本', 'Version'), field('version')),
                  _detail(
                    context.agmaText('构建号', 'Build number'),
                    field('build'),
                  ),
                  if (!system) ...[
                    _detail(
                      context.agmaText('开发者', 'Developer'),
                      _developer.isEmpty
                          ? context.agmaText('Agma 项目组', 'Agma team')
                          : _developer,
                    ),
                    if (license case final license?)
                      _detail(context.agmaText('许可证', 'License'), license),
                    if (externalLink case final link?)
                      ListTile(
                        title: Text(context.agmaText('源代码', 'Source code')),
                        subtitle: Text(link.uri.toString()),
                        trailing: const Icon(Icons.open_in_new_rounded),
                        onTap: () async {
                          final messenger = ScaffoldMessenger.of(context);
                          final failed = context.agmaText(
                            '暂时无法打开链接',
                            'Could not open the link',
                          );
                          try {
                            await openLink(link.uri);
                          } on DisplayableFailure {
                            messenger.showSnackBar(
                              SnackBar(content: Text(failed)),
                            );
                          }
                        },
                      ),
                    ListTile(
                      title: Text(
                        context.agmaText('开源组件许可', 'Open source licenses'),
                      ),
                      trailing: const Icon(Icons.chevron_right_rounded),
                      onTap: () => showLicensePage(
                        context: context,
                        applicationName: appTitle,
                        applicationVersion: values['version'],
                      ),
                    ),
                  ] else
                    Padding(
                      padding: const EdgeInsets.all(16),
                      child: OutlinedButton.icon(
                        icon: const Icon(Icons.copy_rounded),
                        label: Text(
                          context.agmaText('复制全部信息', 'Copy all details'),
                        ),
                        onPressed: snapshot.hasData
                            ? () async {
                                final messenger = ScaffoldMessenger.of(context);
                                final copied = context.agmaText(
                                  '已复制，可粘贴到问题反馈中',
                                  'Copied. Paste it into your issue report.',
                                );
                                await Clipboard.setData(
                                  ClipboardData(text: summary),
                                );
                                messenger.showSnackBar(
                                  SnackBar(content: Text(copied)),
                                );
                              }
                            : null,
                      ),
                    ),
                ],
              );
            },
          ),
        ),
      ),
    );
  }

  Widget _detail(String title, String value) =>
      ListTile(title: Text(title), subtitle: Text(value));

  void _openLink(Uri uri) async {
    final messenger = ScaffoldMessenger.of(context);
    final errorMessage = context.agmaText(
      '暂时无法打开链接',
      'Could not open the link',
    );
    try {
      await widget.openLink(uri);
    } on DisplayableFailure {
      if (messenger.mounted) {
        messenger.showSnackBar(SnackBar(content: Text(errorMessage)));
      }
    }
  }

  Future<void> _changeLanguage(AgmaLanguage language) async {
    final messenger = ScaffoldMessenger.of(context);
    final errorText = context.agmaText(
      '无法保存语言设置。',
      'Could not save the language setting.',
    );
    final selected = await showAgmaDialog<Locale>(
      context: context,
      builder: (context) => SimpleDialog(
        title: Text(context.agmaText('语言', 'Language')),
        children: [
          for (final (locale, label) in const [
            (AgmaLanguage.english, 'English'),
            (AgmaLanguage.chinese, '简体中文'),
          ])
            SimpleDialogOption(
              onPressed: () => Navigator.of(context).pop(locale),
              child: Row(
                children: [
                  Expanded(child: Text(label)),
                  if (locale == language.locale) const Icon(Icons.check),
                ],
              ),
            ),
        ],
      ),
    );
    if (selected == null) return;
    try {
      await language.select(selected);
    } catch (_) {
      if (messenger.mounted) {
        messenger.showSnackBar(SnackBar(content: Text(errorText)));
      }
    }
  }

  @override
  Widget build(BuildContext context) => Drawer(
    semanticLabel: context.agmaText('Agma 菜单', 'Agma menu'),
    elevation: 0,
    backgroundColor: Colors.transparent,
    surfaceTintColor: Colors.transparent,
    child: SafeArea(
      minimum: const EdgeInsets.fromLTRB(12, 12, 8, 12),
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 8),
        child: AgmaGlass(
          radius: 28,
          child: TweenAnimationBuilder<double>(
            tween: Tween(begin: 0, end: 1),
            duration: MediaQuery.disableAnimationsOf(context)
                ? Duration.zero
                : const Duration(milliseconds: 220),
            curve: Curves.easeOut,
            builder: (context, opacity, child) => Opacity(
              opacity: opacity,
              alwaysIncludeSemantics: true,
              child: child,
            ),
            child: Material(
              type: MaterialType.transparency,
              child: ListView(
                padding: const EdgeInsets.fromLTRB(12, 14, 12, 12),
                children: [
                  FutureBuilder<Map<String, String>>(
                    future: _info,
                    builder: (context, snapshot) => ListTile(
                      contentPadding: const EdgeInsetsDirectional.only(
                        start: 8,
                      ),
                      leading: widget.logo,
                      trailing: IconButton(
                        tooltip: context.agmaText('关闭菜单', 'Close menu'),
                        icon: const Icon(Icons.close_rounded, size: 20),
                        onPressed: () => Navigator.pop(context),
                      ),
                      title: Text(
                        widget.title,
                        style: Theme.of(context).textTheme.titleLarge,
                      ),
                      subtitle: switch (snapshot.data?['version']) {
                        final version? => Text(
                          (context.agmaUsesChinese
                              ? '版本 $version'
                              : 'Version $version'),
                        ),
                        null => null,
                      },
                    ),
                  ),
                  const Padding(
                    padding: EdgeInsets.symmetric(horizontal: 10, vertical: 12),
                    child: Divider(),
                  ),
                  for (final item in [
                    ...widget.items,
                    AgmaMenuItem(
                      icon: Icons.info_outline_rounded,
                      title: context.agmaText('系统信息', 'System information'),
                      onSelected: () => _showDetails(system: true),
                    ),
                    AgmaMenuItem(
                      icon: Icons.badge_outlined,
                      title: context.agmaText(
                        '关于 ${widget.title}',
                        'About ${widget.title}',
                      ),
                      onSelected: () => _showDetails(system: false),
                    ),
                    if (widget.privacyPolicy case final uri?)
                      AgmaMenuItem(
                        icon: Icons.privacy_tip_outlined,
                        title: context.agmaText('隐私政策', 'Privacy policy'),
                        onSelected: () => _openLink(uri),
                      ),
                    if (widget.externalLink case final link?)
                      AgmaMenuItem(
                        icon: link.icon,
                        title: link.title,
                        onSelected: () => _openLink(link.uri),
                      ),
                    if (AgmaLanguageScope.maybeOf(context)?.language
                        case final language?)
                      AgmaMenuItem(
                        icon: Icons.language_rounded,
                        title: context.agmaText('语言', 'Language'),
                        onSelected: () => _changeLanguage(language),
                      ),
                  ])
                    ListTile(
                      shape: RoundedRectangleBorder(
                        borderRadius: BorderRadius.circular(16),
                      ),
                      contentPadding: const EdgeInsets.symmetric(
                        horizontal: 14,
                      ),
                      minLeadingWidth: 24,
                      horizontalTitleGap: 12,
                      leading: Icon(item.icon, size: 22),
                      title: Text(item.title),
                      onTap: () {
                        Navigator.of(context).pop();
                        item.onSelected();
                      },
                    ),
                ],
              ),
            ),
          ),
        ),
      ),
    ),
  );
}

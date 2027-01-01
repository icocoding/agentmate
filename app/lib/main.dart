import 'package:agentmate_device/agentmate_device.dart';
import 'package:agentmate_device/direct_connections.dart';
import 'package:agentmate_sessions/agentmate_sessions.dart'
    show DisplayableFailure;
import 'package:agentmate_sessions/agma_ui.dart' as ui;
import 'package:agentmate_sessions/ui/language.dart';
import 'package:flutter/foundation.dart' show defaultTargetPlatform;
import 'package:flutter/material.dart';

import 'demo.dart';

export 'package:agentmate_device/direct_connections.dart'
    show Conversation, LocalState, Projects, Threads;

void main() => runApp(const AgmaApp());

final _communityRepositoryLink = (
  icon: Icons.code_rounded,
  title: 'GitHub',
  uri: Uri.https('github.com', '/icocoding/agentmate'),
);
final _privacyPolicy = Uri.https('agentmate.link', '/privacy');

class AgmaApp extends StatefulWidget {
  const AgmaApp({super.key, this.platform});
  final DevicePlatform? platform;
  @override
  State<AgmaApp> createState() => _AgmaAppState();
}

class _AgmaAppState extends State<AgmaApp> {
  final navigator = GlobalKey<NavigatorState>();
  late final platform = widget.platform ?? NativeDevicePlatform(navigator);
  @override
  Widget build(BuildContext context) => AgmaLanguageHost(
    builder: (locale) => MaterialApp(
      title: 'Agma',
      debugShowCheckedModeBanner: false,
      navigatorKey: navigator,
      locale: locale,
      supportedLocales: AgmaLanguage.supportedLocales,
      localizationsDelegates: AgmaLanguage.delegates,
      theme: ui.agmaTheme(Brightness.light),
      darkTheme: ui.agmaTheme(Brightness.dark),
      builder: (context, child) => ui.AgmaWorkspace(
        compactThreadStatus: true,
        child: ui.agmaBackdrop(context, child),
      ),
      home: _CommunityConnections(platform),
    ),
  );
}

class _CommunityConnections extends StatefulWidget {
  const _CommunityConnections(this.platform);
  final DevicePlatform platform;

  @override
  State<_CommunityConnections> createState() => _CommunityConnectionsState();
}

class _CommunityConnectionsState extends State<_CommunityConnections> {
  late final store = LocalState(widget.platform);

  Future<void> _openPrivacy() async {
    try {
      await widget.platform.openMessageLink(_privacyPolicy);
    } on DisplayableFailure {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            context.agmaText('暂时无法打开链接', 'Could not open the link'),
          ),
        ),
      );
    }
  }

  @override
  void dispose() {
    store.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => DirectConnections(
    store,
    builder: (context, direct) => ui.ConnectionsPage(
      drawer: ui.AgmaAppMenu(
        title: 'Agma',
        logo: Image.asset('assets/agma-logo.png', width: 40, height: 40),
        openLink: widget.platform.openMessageLink,
        connection: direct.hasHosts
            ? context.agmaText('已连接电脑', 'Computer connected')
            : context.agmaText('未配对', 'Not paired'),
        externalLink: _communityRepositoryLink,
        privacyPolicy: _privacyPolicy,
        license: 'Apache-2.0',
        items: [
          if (direct.openWatched case final open?)
            ui.AgmaMenuItem(
              icon: Icons.bookmark_outline,
              title: ui.watchedConversationsLabel(context),
              onSelected: open,
            ),
        ],
      ),
      onAdd: direct.pair,
      onRefresh: direct.refresh,
      sections: [
        ...direct.sections,
        if (!direct.hasHosts &&
            (defaultTargetPlatform == TargetPlatform.android ||
                defaultTargetPlatform == TargetPlatform.iOS))
          DemoEntry(
            onPrivacy: defaultTargetPlatform == TargetPlatform.android
                ? _openPrivacy
                : null,
          ),
      ],
    ),
  );
}

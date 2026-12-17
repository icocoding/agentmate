import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../agentmate_sessions.dart';

abstract interface class AgmaLocalizedFailure implements DisplayableFailure {
  String localizedDescription({required bool chinese});
}

String agmaFailureText(BuildContext context, DisplayableFailure error) =>
    error is AgmaLocalizedFailure
    ? error.localizedDescription(chinese: context.agmaUsesChinese)
    : error.description;

class AgmaLanguage extends ChangeNotifier {
  static const english = Locale('en');
  static const chinese = Locale('zh');
  static const supportedLocales = [english, chinese];
  static const delegates = GlobalMaterialLocalizations.delegates;
  static const _key = 'agma.ui.language';

  Locale _locale = english;
  Locale get locale => _locale;
  bool _chosen = false;
  bool _disposed = false;
  Future<void> _pendingWrite = Future.value();

  Future<void> restore() async {
    try {
      final prefs = await SharedPreferences.getInstance();
      if (!_disposed && !_chosen && prefs.getString(_key) == 'zh') {
        _locale = chinese;
        notifyListeners();
      }
    } catch (_) {
      // English remains available if the preference store cannot be opened.
    }
  }

  Future<void> select(Locale locale) {
    return _pendingWrite = _pendingWrite.catchError((Object _) {}).then((
      _,
    ) async {
      final prefs = await SharedPreferences.getInstance();
      if (!await prefs.setString(_key, locale.languageCode)) {
        throw StateError('Unable to save the language preference');
      }
      _chosen = true;
      if (!_disposed && _locale != locale) {
        _locale = locale;
        notifyListeners();
      }
    });
  }

  @override
  void dispose() {
    _disposed = true;
    super.dispose();
  }
}

class AgmaLanguageHost extends StatefulWidget {
  const AgmaLanguageHost({super.key, required this.builder});

  final Widget Function(Locale locale) builder;

  @override
  State<AgmaLanguageHost> createState() => _AgmaLanguageHostState();
}

class _AgmaLanguageHostState extends State<AgmaLanguageHost> {
  final language = AgmaLanguage();

  @override
  void initState() {
    super.initState();
    unawaited(language.restore());
  }

  @override
  void dispose() {
    language.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: language,
    builder: (context, _) => AgmaLanguageScope(
      language: language,
      locale: language.locale,
      child: widget.builder(language.locale),
    ),
  );
}

class AgmaLanguageScope extends InheritedWidget {
  const AgmaLanguageScope({
    super.key,
    required this.language,
    required this.locale,
    required super.child,
  });

  final AgmaLanguage language;
  final Locale locale;

  static AgmaLanguageScope? maybeOf(BuildContext context) =>
      context.dependOnInheritedWidgetOfExactType<AgmaLanguageScope>();

  @override
  bool updateShouldNotify(AgmaLanguageScope oldWidget) =>
      locale != oldWidget.locale || language != oldWidget.language;
}

extension AgmaTranslation on BuildContext {
  bool get agmaUsesChinese =>
      AgmaLanguageScope.maybeOf(this)?.locale != AgmaLanguage.english;

  String agmaText(String chinese, String english) =>
      agmaUsesChinese ? chinese : english;
}

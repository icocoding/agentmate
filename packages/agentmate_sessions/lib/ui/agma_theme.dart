import 'package:flutter/cupertino.dart' show CupertinoPageTransitionsBuilder;
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'glass.dart';

class _AgmaPageTransitions extends PageTransitionsBuilder {
  const _AgmaPageTransitions(this.platform);

  final PageTransitionsBuilder platform;

  @override
  Widget buildTransitions<T>(
    PageRoute<T> route,
    BuildContext context,
    Animation<double> animation,
    Animation<double> secondaryAnimation,
    Widget child,
  ) {
    // During an interactive swipe, both pages are visible. Each moving page
    // must paint its own opaque surface over the page underneath.
    if (platform is CupertinoPageTransitionsBuilder) {
      child = ClipRect(child: agmaBackdrop(context, child));
    }
    // Hand off content at the same point in both directions for tap navigation.
    final interactive = route.navigator?.userGestureInProgress ?? false;
    if (!interactive && !route.fullscreenDialog) {
      child = FadeTransition(
        opacity: secondaryAnimation
            .drive(
              CurveTween(curve: const Interval(0, .3, curve: Curves.easeOut)),
            )
            .drive(Tween(begin: 1.0, end: 0.0)),
        child: FadeTransition(
          opacity: animation.drive(
            CurveTween(curve: const Interval(.3, .65, curve: Curves.easeOut)),
          ),
          child: child,
        ),
      );
    }
    return platform.buildTransitions(
      route,
      context,
      animation,
      secondaryAnimation,
      child,
    );
  }
}

const agmaToolbarHeight = 52.0;

ThemeData agmaTheme(Brightness brightness) {
  final dark = brightness == Brightness.dark;
  final colors =
      ColorScheme.fromSeed(
        seedColor: const Color(0xff007aff),
        brightness: brightness,
      ).copyWith(
        primary: dark ? const Color(0xff80beff) : const Color(0xff0066d6),
        onPrimary: dark ? const Color(0xff092342) : Colors.white,
        primaryContainer: dark
            ? const Color(0xff244774)
            : const Color(0xffd9edff),
        onPrimaryContainer: dark
            ? const Color(0xffe4f2ff)
            : const Color(0xff064883),
        surface: dark ? const Color(0xff101827) : const Color(0xfff2f6fc),
        onSurface: dark ? const Color(0xfff2f6ff) : const Color(0xff142034),
        onSurfaceVariant: dark
            ? const Color(0xffb7c4d7)
            : const Color(0xff46576f),
        surfaceContainerLowest: dark ? const Color(0xff0c1320) : Colors.white,
        surfaceContainerLow: dark ? const Color(0xff202b3d) : Colors.white,
        surfaceContainer: dark
            ? const Color(0xff283548)
            : const Color(0xffe8eff9),
        surfaceContainerHigh: dark
            ? const Color(0xff344257)
            : const Color(0xffdee7f4),
        outline: dark ? const Color(0xff8b9bb2) : const Color(0xff687b95),
        outlineVariant: dark
            ? const Color(0xff414e64)
            : const Color(0xffcdd9e8),
      );
  final base = ThemeData(useMaterial3: true, colorScheme: colors);
  final type = base.textTheme;
  final field = OutlineInputBorder(borderRadius: BorderRadius.circular(16));
  return base.copyWith(
    scaffoldBackgroundColor: Colors.transparent,
    pageTransitionsTheme: const PageTransitionsTheme(
      builders: {
        TargetPlatform.iOS: _AgmaPageTransitions(
          CupertinoPageTransitionsBuilder(),
        ),
        TargetPlatform.android: _AgmaPageTransitions(
          PredictiveBackPageTransitionsBuilder(),
        ),
      },
    ),
    splashFactory: InkRipple.splashFactory,
    iconButtonTheme: IconButtonThemeData(
      style: IconButton.styleFrom(minimumSize: const Size.square(44)),
    ),
    textButtonTheme: TextButtonThemeData(
      style: TextButton.styleFrom(
        minimumSize: const Size(0, 44),
        textStyle: type.labelLarge?.copyWith(fontWeight: FontWeight.w600),
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        minimumSize: const Size(0, 48),
        backgroundColor: colors.surfaceContainerLow.withValues(alpha: .65),
        side: BorderSide(color: colors.outlineVariant),
      ),
    ),
    textTheme: type.copyWith(
      headlineMedium: type.headlineMedium?.copyWith(
        fontWeight: FontWeight.w800,
      ),
      titleLarge: type.titleLarge?.copyWith(fontWeight: FontWeight.w700),
      titleMedium: type.titleMedium?.copyWith(fontWeight: FontWeight.w600),
    ),
    appBarTheme: AppBarThemeData(
      systemOverlayStyle: dark
          ? SystemUiOverlayStyle.light
          : SystemUiOverlayStyle.dark,
      toolbarHeight: agmaToolbarHeight,
      titleSpacing: 20,
      backgroundColor: Colors.transparent,
      elevation: 0,
      actionsPadding: const EdgeInsetsDirectional.only(end: 10),
      iconTheme: IconThemeData(color: colors.primary, size: 22),
      foregroundColor: colors.onSurface,
      surfaceTintColor: Colors.transparent,
      scrolledUnderElevation: 0,
      centerTitle: false,
      titleTextStyle: type.titleLarge?.copyWith(
        color: colors.onSurface,
        fontSize: 20,
        letterSpacing: -.45,
        fontWeight: FontWeight.w700,
      ),
    ),
    cardTheme: CardThemeData(
      margin: const EdgeInsets.only(bottom: 8),
      color: colors.surfaceContainerLow.withValues(alpha: dark ? .91 : .82),
      surfaceTintColor: Colors.transparent,
      elevation: 2,
      shadowColor: dark ? const Color(0x66000000) : const Color(0x25324c76),
      clipBehavior: Clip.antiAlias,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(22),
        side: BorderSide(color: dark ? const Color(0x30ffffff) : Colors.white),
      ),
    ),
    dividerTheme: DividerThemeData(color: colors.outlineVariant, space: 1),
    listTileTheme: ListTileThemeData(
      iconColor: colors.onSurfaceVariant,
      titleTextStyle: type.titleMedium?.copyWith(
        color: colors.onSurface,
        fontWeight: FontWeight.w600,
      ),
      subtitleTextStyle: type.bodySmall?.copyWith(
        color: colors.onSurfaceVariant,
      ),
    ),
    inputDecorationTheme: InputDecorationThemeData(
      filled: true,
      fillColor: colors.surfaceContainerLowest.withValues(alpha: .72),
      border: field,
      enabledBorder: field.copyWith(
        borderSide: BorderSide(color: colors.outlineVariant),
      ),
      focusedBorder: field.copyWith(
        borderSide: BorderSide(color: colors.primary, width: 2),
      ),
      labelStyle: TextStyle(color: colors.onSurfaceVariant),
      contentPadding: const EdgeInsets.symmetric(horizontal: 14, vertical: 15),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        minimumSize: const Size(0, 48),
        shape: const StadiumBorder(),
        elevation: 2,
        shadowColor: colors.primary.withValues(alpha: .35),
        textStyle: type.labelLarge?.copyWith(fontWeight: FontWeight.w700),
        disabledBackgroundColor: colors.surfaceContainerHigh,
        disabledForegroundColor: colors.onSurfaceVariant,
      ),
    ),
    progressIndicatorTheme: ProgressIndicatorThemeData(
      color: colors.primary,
      linearMinHeight: 3,
    ),
    drawerTheme: const DrawerThemeData(
      backgroundColor: Colors.transparent,
      surfaceTintColor: Colors.transparent,
      elevation: 0,
      scrimColor: Color(0x380b1424),
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadiusDirectional.horizontal(
          end: Radius.circular(28),
        ),
      ),
    ),
    dialogTheme: DialogThemeData(
      backgroundColor: colors.surfaceContainerLow.withValues(alpha: .92),
      elevation: 0,
      surfaceTintColor: Colors.transparent,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(26),
        side: BorderSide(
          color: Colors.white.withValues(alpha: dark ? .22 : .9),
        ),
      ),
    ),
    popupMenuTheme: PopupMenuThemeData(
      color: colors.surfaceContainerLow,
      surfaceTintColor: Colors.transparent,
      elevation: 4,
      shadowColor: const Color(0x260b1424),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(20)),
      textStyle: type.bodyLarge?.copyWith(color: colors.onSurface),
    ),
    bottomSheetTheme: BottomSheetThemeData(
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(28)),
      ),
      backgroundColor: colors.surfaceContainerLow,
      surfaceTintColor: Colors.transparent,
    ),
  );
}

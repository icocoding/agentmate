import 'package:flutter/material.dart';

ThemeData agmaTheme(Brightness brightness) {
  final dark = brightness == Brightness.dark;
  final colors =
      ColorScheme.fromSeed(
        seedColor: const Color(0xff424de8),
        brightness: brightness,
      ).copyWith(
        primary: dark ? const Color(0xffb9c2ff) : const Color(0xff3543c4),
        onPrimary: dark ? const Color(0xff1b267a) : Colors.white,
        primaryContainer: dark
            ? const Color(0xff2c366b)
            : const Color(0xffe5e9ff),
        onPrimaryContainer: dark
            ? const Color(0xffedf0ff)
            : const Color(0xff1c2b70),
        surface: dark ? const Color(0xff10141f) : const Color(0xfff6f7fc),
        onSurface: dark ? const Color(0xffeef0f9) : const Color(0xff171e32),
        onSurfaceVariant: dark
            ? const Color(0xffa8b2c9)
            : const Color(0xff505b74),
        surfaceContainerLowest: dark ? const Color(0xff0c1019) : Colors.white,
        surfaceContainerLow: dark ? const Color(0xff161c29) : Colors.white,
        surfaceContainer: dark
            ? const Color(0xff1d2535)
            : const Color(0xffeef1f8),
        surfaceContainerHigh: dark
            ? const Color(0xff252e42)
            : const Color(0xffe7ebf5),
        outline: dark ? const Color(0xff7b88a6) : const Color(0xff727e98),
        outlineVariant: dark
            ? const Color(0xff38445d)
            : const Color(0xffd5dcec),
      );
  final base = ThemeData(useMaterial3: true, colorScheme: colors);
  final type = base.textTheme;
  final field = OutlineInputBorder(borderRadius: BorderRadius.circular(13));
  return base.copyWith(
    scaffoldBackgroundColor: colors.surface,
    textTheme: type.copyWith(
      headlineMedium: type.headlineMedium?.copyWith(
        fontWeight: FontWeight.w800,
      ),
      titleLarge: type.titleLarge?.copyWith(fontWeight: FontWeight.w700),
      titleMedium: type.titleMedium?.copyWith(fontWeight: FontWeight.w600),
    ),
    appBarTheme: AppBarThemeData(
      backgroundColor: colors.surface,
      foregroundColor: colors.onSurface,
      surfaceTintColor: Colors.transparent,
      scrolledUnderElevation: 0,
      centerTitle: false,
      titleTextStyle: type.titleLarge?.copyWith(
        color: colors.onSurface,
        fontWeight: FontWeight.w700,
      ),
    ),
    cardTheme: CardThemeData(
      margin: const EdgeInsets.only(bottom: 8),
      color: colors.surfaceContainerLow,
      surfaceTintColor: Colors.transparent,
      elevation: 0,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(16),
        side: BorderSide(color: colors.outlineVariant),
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
      border: field,
      enabledBorder: field.copyWith(
        borderSide: BorderSide(color: colors.outline),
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
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(13)),
        textStyle: type.labelLarge?.copyWith(fontWeight: FontWeight.w700),
        disabledBackgroundColor: colors.surfaceContainerHigh,
        disabledForegroundColor: colors.onSurfaceVariant,
      ),
    ),
    progressIndicatorTheme: ProgressIndicatorThemeData(
      color: colors.primary,
      linearMinHeight: 3,
    ),
    bottomSheetTheme: BottomSheetThemeData(
      backgroundColor: colors.surfaceContainerLow,
      surfaceTintColor: Colors.transparent,
    ),
  );
}

// Couleurs et styles : un salon de cinéma la nuit, une touche ambrée.

import 'package:flutter/material.dart';

class Couleurs {
  static const fond = Color(0xFF0D0E12);
  static const surface = Color(0xFF16181F);
  static const surfaceHaute = Color(0xFF20232C);
  static const ligne = Color(0xFF2C303B);
  static const ambre = Color(0xFFF4A940);
  static const ambreSombre = Color(0xFF9A6418);
  static const texte = Color(0xFFF2F0EC);
  static const texteDoux = Color(0xFFA9ADB8);
  static const texteFaible = Color(0xFF6E7380);
  static const rouge = Color(0xFFE5534B);
  static const vert = Color(0xFF4CC38A);
}

/// Cadre de focus des boutons (télécommande, clavier) : bien visible de loin.
WidgetStateProperty<BorderSide?> _cadre(BorderSide? sinon, {Color couleur = Couleurs.ambre}) =>
    WidgetStateProperty.resolveWith((etats) => etats.contains(WidgetState.focused) ? BorderSide(color: couleur, width: 3) : sinon);

ThemeData themeLecteur() {
  final base = ThemeData(
    useMaterial3: true,
    brightness: Brightness.dark,
    colorScheme: const ColorScheme.dark(
      primary: Couleurs.ambre,
      onPrimary: Color(0xFF1A1206),
      secondary: Couleurs.ambre,
      surface: Couleurs.surface,
      onSurface: Couleurs.texte,
      error: Couleurs.rouge,
    ),
    scaffoldBackgroundColor: Couleurs.fond,
    fontFamily: 'Segoe UI',
  );
  return base.copyWith(
    textTheme: base.textTheme.apply(bodyColor: Couleurs.texte, displayColor: Couleurs.texte),
    // Focus bien visible (clavier, télécommande).
    focusColor: Couleurs.ambre.withValues(alpha: 0.25),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        padding: const EdgeInsets.symmetric(horizontal: 22, vertical: 16),
        textStyle: const TextStyle(fontSize: 15, fontWeight: FontWeight.w600),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(10)),
      ).copyWith(side: _cadre(null, couleur: Colors.white)),
    ),
    textButtonTheme: TextButtonThemeData(style: ButtonStyle(side: _cadre(null))),
    iconButtonTheme: IconButtonThemeData(style: ButtonStyle(side: _cadre(null))),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        foregroundColor: Couleurs.texte,
        padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 16),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(10)),
      ).copyWith(side: _cadre(const BorderSide(color: Couleurs.ligne))),
    ),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: Couleurs.surfaceHaute,
      border: OutlineInputBorder(borderRadius: BorderRadius.circular(10), borderSide: BorderSide.none),
      focusedBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(10),
        borderSide: const BorderSide(color: Couleurs.ambre, width: 2),
      ),
    ),
    dialogTheme: const DialogThemeData(backgroundColor: Couleurs.surface),
    snackBarTheme: const SnackBarThemeData(behavior: SnackBarBehavior.floating),
  );
}

/// Couleur d'avatar tirée du nom (toujours la même pour un nom).
Color couleurAvatar(String nom) {
  const palette = [
    Color(0xFFF4A940), Color(0xFF4CC38A), Color(0xFF5B8DEF), Color(0xFFE5534B),
    Color(0xFFB07CF0), Color(0xFF3DBCC9), Color(0xFFEF7FB0), Color(0xFF9CC25A),
  ];
  var h = 0;
  for (final c in nom.codeUnits) {
    h = (h * 31 + c) & 0x7fffffff;
  }
  return palette[h % palette.length];
}

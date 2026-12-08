# IPO Kasauti app (Flutter)

The IPO Kasauti mobile app: Home, IPO list, IPO detail (overview, analysis, demand), calendar,
allotment checker, notifications and profile, in dark/light themes and English/Hindi.
One codebase for Android, iOS, web, macOS and Windows.

All data is sample data in `lib/data/` for now; it is not connected to the backend yet.

## Run

```bash
cd app
flutter pub get
flutter run            # pick a device: Chrome, Android emulator, iOS simulator, macOS, Windows
```

On the web build, add `?screen=analysis&theme=light` to open a given screen and theme.

## Check

```bash
flutter analyze
flutter test
```

## Layout

- `lib/data/` – models, sample IPOs, English/Hindi strings
- `lib/screens/` – one file per screen
- `lib/state.dart` – app state and navigation
- `lib/logic.dart`, `lib/format.dart` – IPO checks, number and date formatting
- `lib/widgets.dart`, `lib/motion.dart` – shared widgets, animations, loading placeholders
- `assets/fonts/` – Inter, Manrope and Noto Sans Devanagari (SIL Open Font License)

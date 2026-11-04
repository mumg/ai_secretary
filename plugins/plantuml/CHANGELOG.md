# PlantUML plugin changes

## [1.0.1] - 2026-11-02

- Input validation now supplies safe, actionable diagnostics through the tool SDK;
  unexpected renderer failures continue to use a generic message.

## [1.0.0] - 2026-11-02

- Added offline PlantUML previews in AI chat, including Cyrillic labels, built-in
  themes and icons, light/dark rendering and bounded PNG output.
- Invalid diagrams report failure instead of publishing PlantUML error pictures
  as completed previews.
- The plugin uses the site icon from plantuml.org.

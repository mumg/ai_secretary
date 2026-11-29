#!/usr/bin/env python3
"""Bundle the same versioned user guide into web, Android, and iOS apps."""

import argparse
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
LANGUAGES = ("ru", "en", "zh")
DESTINATIONS = (
    ROOT / "platforms/web/public/assets",
    ROOT / "platforms/android/app/src/main/assets",
)


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    for language in LANGUAGES:
        source = ROOT / "docs" / "guides" / f"user-guide.{language}.md"
        content = source.read_bytes()
        if not content.startswith(b"# ") or content.count(b"\n## ") < 10:
            raise SystemExit(f"Incomplete user guide: {source}")
        directories = DESTINATIONS + ((ROOT / "platforms/ios/Secretary",) if (ROOT / "platforms/ios/Secretary").exists() else ())
        for directory in directories:
            target = directory / f"user-guide.{language}.md"
            if args.check:
                if not target.exists() or target.read_bytes() != content:
                    raise SystemExit(f"Outdated user guide bundle: {target}")
            else:
                target.write_bytes(content)
    changelog = (ROOT / "CHANGELOG.md").read_bytes()
    changelog_target = ROOT / "platforms/web/public/assets/changelog.md"
    if args.check:
        if not changelog_target.exists() or changelog_target.read_bytes() != changelog:
            raise SystemExit(f"Outdated changelog bundle: {changelog_target}")
    else:
        changelog_target.write_bytes(changelog)
    if not args.check:
        print("User guide and changelog bundled")


if __name__ == "__main__":
    main()

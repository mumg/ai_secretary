#!/usr/bin/env python3
"""Turn the accumulated Unreleased changelog into one version on main."""

from __future__ import annotations

import argparse
import datetime as dt
import re
from pathlib import Path
from zoneinfo import ZoneInfo


ROOT = Path(__file__).resolve().parents[1]
VERSION_RE = re.compile(r"^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$")
UNRELEASED = "## [Не выпущено]\n"
VERSIONED_HEADING = re.compile(r"^## \[\d+\.\d+\.\d+\] - \d{4}-\d{2}-\d{2}$", re.M)
VERSION_DIRECTIVE = re.compile(r"(?m)^<!-- release-version: ([^ \n]+) -->\n?")
BUMP_DIRECTIVE = re.compile(r"(?m)^<!-- release: (minor|major) -->\n?")


def replace_count(text: str, old: str, new: str, expected: int, path: str) -> str:
    count = text.count(old)
    if count != expected:
        raise ValueError(f"{path}: expected {expected} version fields, found {count}")
    return text.replace(old, new)


def promote(root: Path, date: dt.date, finalize_existing: bool = False) -> str | None:
    """Prepare and write all version metadata; return None for an empty backlog."""
    old = (root / "version").read_text(encoding="utf-8").strip()
    match = VERSION_RE.fullmatch(old)
    if not match:
        raise ValueError(f"Invalid root version: {old!r}")
    changelog_path = root / "CHANGELOG.md"
    changelog = changelog_path.read_text(encoding="utf-8")
    if UNRELEASED not in changelog:
        return None
    if changelog.count(UNRELEASED) != 1:
        raise ValueError("CHANGELOG.md must contain one Unreleased section")
    start = changelog.index(UNRELEASED) + len(UNRELEASED)
    next_heading = VERSIONED_HEADING.search(changelog, start)
    if next_heading is None:
        raise ValueError("CHANGELOG.md has no current version section")
    backlog = changelog[start:next_heading.start()].strip()
    if not backlog:
        if finalize_existing:
            if not re.search(rf"(?m)^## \[{re.escape(old)}\] - \d{{4}}-\d{{2}}-\d{{2}}$", changelog):
                raise ValueError(f"CHANGELOG.md has no section for existing version {old}")
            final_changelog = changelog[:start-len(UNRELEASED)] + changelog[next_heading.start():]
            changelog_path.write_text(final_changelog, encoding="utf-8")
            (root / "platforms/web/public/assets/changelog.md").write_text(final_changelog, encoding="utf-8")
            return old
        return None
    if not re.search(r"(?m)^- \S", backlog):
        raise ValueError("Unreleased backlog must contain at least one change")
    directives = BUMP_DIRECTIVE.findall(backlog)
    if len(directives) > 1:
        raise ValueError("Unreleased backlog has multiple release directives")
    bump = directives[0] if directives else "patch"
    requested = VERSION_DIRECTIVE.findall(backlog)
    if len(requested) > 1 or requested and directives:
        raise ValueError("Conflicting release directives")
    backlog = VERSION_DIRECTIVE.sub("", BUMP_DIRECTIVE.sub("", backlog)).strip()
    major, minor, patch = map(int, match.groups())
    if bump == "major":
        new = f"{major + 1}.0.0"
    elif bump == "minor":
        new = f"{major}.{minor + 1}.0"
    else:
        new = f"{major}.{minor}.{patch + 1}"
    if requested:
        candidate = requested[0]
        if not VERSION_RE.fullmatch(candidate) or tuple(map(int, candidate.split("."))) <= (major, minor, patch):
            raise ValueError("Requested release version must be valid and newer")
        new = candidate
    if f"## [{new}]" in changelog:
        raise ValueError(f"CHANGELOG.md already contains {new}")
    new_changelog = (changelog[:start-len(UNRELEASED)] + f"## [{new}] - {date.isoformat()}\n\n" +
                     backlog + "\n\n" + changelog[next_heading.start():])

    updates: dict[Path, str] = {root / "version": new + "\n", changelog_path: new_changelog,
                                root / "platforms/web/public/assets/changelog.md": new_changelog}
    metadata = {
        "backend/pyproject.toml": (f'version = "{old}"', f'version = "{new}"', 1),
        "platforms/windows/installer.iss": (f'#define AppVersion "{old}"', f'#define AppVersion "{new}"', 1),
        "platforms/macos/package.json": (f'"version": "{old}"', f'"version": "{new}"', 1),
        "platforms/macos/package-lock.json": (f'"version": "{old}"', f'"version": "{new}"', 2),
        "platforms/light-desktop/package.json": (f'"version": "{old}"', f'"version": "{new}"', 1),
        "platforms/light-desktop/package-lock.json": (f'"version": "{old}"', f'"version": "{new}"', 2),
        "backend/internal/server/llm_fix_manifest.json":
            (f'"release_version": "{old}"', f'"release_version": "{new}"', 1),
    }
    for relative, (old_field, new_field, expected) in metadata.items():
        path = root / relative
        updates[path] = replace_count(path.read_text(encoding="utf-8"), old_field, new_field,
                                      expected, relative)
    for path, content in updates.items():
        path.write_text(content, encoding="utf-8")
    return new


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=ROOT)
    parser.add_argument("--date", type=dt.date.fromisoformat,
                        default=dt.datetime.now(ZoneInfo("Europe/Moscow")).date())
    parser.add_argument("--finalize-existing", action="store_true",
                        help="Remove an empty Unreleased section from an already versioned release")
    args = parser.parse_args()
    version = promote(args.root, args.date, args.finalize_existing)
    print(f"Prepared release {version}" if version else "No Unreleased changes to promote")


if __name__ == "__main__":
    main()

#!/usr/bin/env python3
"""Check that the current source version has a changelog entry."""

import datetime
import re
import subprocess
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
VERSION = (ROOT / "version").read_text(encoding="utf-8").strip()
CHANGELOG = (ROOT / "CHANGELOG.md").read_text(encoding="utf-8")


def main():
    if not re.fullmatch(r"(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)", VERSION):
        raise ValueError(f"Invalid version: {VERSION}")
    branch = subprocess.check_output(["git", "branch", "--show-current"], cwd=ROOT, text=True).strip()
    has_unreleased = "## [Не выпущено]" in CHANGELOG
    if branch == "main" and has_unreleased:
        raise ValueError("CHANGELOG.md must not contain 'Не выпущено' on main")
    if branch == "devel" and not has_unreleased:
        raise ValueError("CHANGELOG.md is missing the 'Не выпущено' section on devel")

    headings = list(re.finditer(r"^## \[(\d+\.\d+\.\d+)\] - (\d{4}-\d{2}-\d{2})$", CHANGELOG, re.M))
    versions = []
    for heading in headings:
        datetime.date.fromisoformat(heading.group(2))
        versions.append(heading.group(1))
    if len(versions) != len(set(versions)):
        raise ValueError("CHANGELOG.md contains duplicate version sections")
    if VERSION not in versions:
        raise ValueError(f"CHANGELOG.md is missing a section for {VERSION}")
    if versions != sorted(versions, key=lambda value: tuple(map(int, value.split("."))), reverse=True) or versions[0] != VERSION:
        raise ValueError("CHANGELOG.md versions must be newest first, starting with the current version")

    current = headings[versions.index(VERSION)]
    following = CHANGELOG.find("\n## [", current.end())
    body = CHANGELOG[current.end():following if following >= 0 else None]
    if not re.search(r"^- .+", body, re.M):
        raise ValueError(f"CHANGELOG.md has no changes for {VERSION}")
    print(f"CHANGELOG.md contains changes for {VERSION}")


if __name__ == "__main__":
    main()

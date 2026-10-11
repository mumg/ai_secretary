#!/usr/bin/env python3
"""Bind a Remote installer to its source commit before publication."""

import argparse
import hashlib
import json
from pathlib import Path
import re


ROOT = Path(__file__).resolve().parent.parent


def sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def metadata(directory: Path, platform: str, version: str, commit: str) -> dict:
    if platform not in ("mac", "win", "linux"):
        raise ValueError("Invalid platform")
    if not re.fullmatch(r"\d+\.\d+\.\d+", version) or not re.fullmatch(r"[0-9a-f]{40}", commit):
        raise ValueError("Invalid version or source commit")
    if platform == "linux":
        names = [f"AI-Secretary-Remote-{version}-linux-{arch}.{extension}"
                 for arch, extension in (("x86_64", "AppImage"), ("amd64", "deb"), ("x86_64", "rpm"))]
        present = sorted(path.name for extension in ("AppImage", "deb", "rpm")
                         for path in directory.glob(f"*.{extension}"))
        if present != sorted(names):
            raise ValueError("Exactly the expected Remote Linux packages must be present")
        checksums = []
        for name in names:
            checksums.append(f"{sha256(directory / name)}  {name}")
        return {"schema": 1, "platform": platform, "version": version,
                "commit": commit, "files": names, "checksum": "\n".join(checksums)}
    name = f"AI-Secretary-Remote-{version}-{'mac-universal.dmg' if platform == 'mac' else 'win-x64.exe'}"
    pattern = "*.dmg" if platform == "mac" else "*.exe"
    if sorted(path.name for path in directory.glob(pattern)) != [name]:
        raise ValueError("Exactly the expected Remote installer must be present")
    artifact = directory / name
    if platform == "win":
        with artifact.open("rb") as stream:
            if stream.read(2) != b"MZ":
                raise ValueError("Windows installer is not a PE executable")
    digest = sha256(artifact)
    checksum = f"{digest}  {name}"
    return {"schema": 1, "platform": platform, "version": version,
            "commit": commit, "file": name, "sha256": digest, "checksum": checksum}


def create(directory: Path, platform: str, version: str, commit: str) -> dict:
    result = metadata(directory, platform, version, commit)
    (directory / "SHA256SUMS").write_text(result["checksum"] + "\n", encoding="utf-8")
    (directory / "artifact.json").write_text(json.dumps(result, indent=2) + "\n", encoding="utf-8")
    return result


def verify(directory: Path, platform: str, version: str, commit: str) -> dict:
    expected = metadata(directory, platform, version, commit)
    if (directory / "SHA256SUMS").read_text(encoding="utf-8").strip() != expected["checksum"]:
        raise ValueError("Remote installer checksum mismatch")
    if json.loads((directory / "artifact.json").read_text(encoding="utf-8")) != expected:
        raise ValueError("Remote installer provenance mismatch")
    return expected


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("create", "verify"))
    parser.add_argument("--platform", choices=("mac", "win", "linux"), required=True)
    parser.add_argument("--sha", required=True)
    args = parser.parse_args()
    version = (ROOT / "version").read_text(encoding="utf-8").strip()
    directory = ROOT / "dist/light-desktop"
    result = (create if args.action == "create" else verify)(directory, args.platform, version, args.sha)
    print(f"Remote artifact {args.action}: {', '.join(result.get('files', [result.get('file', '')]))}")

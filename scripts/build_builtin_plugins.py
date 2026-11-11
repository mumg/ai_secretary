"""Build and verify the source plugins included in desktop releases."""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import shutil
from pathlib import Path
import subprocess
import sys
import zipfile

ROOT = Path(__file__).resolve().parent.parent
PLUGINS = ("jira", "confluence", "mts_link", "gitlab", "office", "plantuml", "mermaid", "drawio")


def build(destination: Path) -> None:
    destination.mkdir(parents=True, exist_ok=True)
    # Reused build directories must not ship the retired executable alongside its skill.
    (destination / "mr_workflow.secretary-plugin").unlink(missing_ok=True)
    # The Office package keeps its installed ID but has a new distribution name.
    (destination / "microsoft_office.secretary-plugin").unlink(missing_ok=True)
    metadata = []
    for name in PLUGINS:
        if name in {"office", "plantuml", "mermaid", "drawio"}:
            # Always bundle the current source and locked dependencies, never a
            # stale locally built Node.js runtime.
            npm = shutil.which("npm.cmd" if os.name == "nt" else "npm")
            if npm is None:
                raise RuntimeError("npm is required to build the bundled Node.js plugins")
            subprocess.run([npm, "ci", "--ignore-scripts", "--no-audit", "--no-fund"],
                           cwd=ROOT / "plugins" / name, check=True)
            subprocess.run([npm, "run", "build"], cwd=ROOT / "plugins" / name, check=True)
        package = destination / f"{name}.secretary-plugin"
        subprocess.run([sys.executable, str(ROOT / "plugins" / name / "build_plugin.py"),
                        "--output", str(package)], check=True)
        raw = package.read_bytes()
        if not raw or len(raw) > 32 << 20:
            raise ValueError(f"Invalid bundled plugin size: {name}")
        with zipfile.ZipFile(package) as archive:
            manifest = json.loads(archive.read("manifest.json"))
            expected_id = {"mts_link": "mts_link_meetings", "office": "microsoft_office", "plantuml": "plantuml", "mermaid": "mermaid", "drawio": "drawio"}.get(name, f"{name}_resources")
            if manifest["id"] != expected_id:
                raise ValueError(f"Unexpected bundled plugin ID: {name}")
            for file, expected in manifest["sha256"].items():
                if hashlib.sha256(archive.read(file)).hexdigest() != expected:
                    raise ValueError(f"Invalid bundled plugin checksum: {name}/{file}")
        metadata.append({"id": manifest["id"], "version": manifest["version"],
                         "file": package.name, "sha256": hashlib.sha256(raw).hexdigest()})
    (destination / "plugins.json").write_text(json.dumps(metadata, ensure_ascii=False, indent=2) + "\n",
                                               encoding="utf-8")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("destination", type=Path)
    build(parser.parse_args().destination)

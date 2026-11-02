"""Package the self-contained PlantUML renderer after npm run build."""
import argparse
import hashlib
import json
from pathlib import Path
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
VERSION = json.loads((HERE / "package.json").read_text(encoding="utf-8"))["version"]


def build(output: Path) -> None:
    files = {name: (HERE / name).read_bytes() for name in (
        "dist/plugin.cjs", "dist/icon.png", "dist/THIRD_PARTY_NOTICES.txt", "tools.json",
    )}
    if any(len(data) > 64 << 20 for data in files.values()) or sum(map(len, files.values())) > 96 << 20:
        raise ValueError("Plugin exceeds the host package limits")
    manifest = {
        "id": "plantuml", "label": "PlantUML", "version": VERSION,
        "kind": "tools", "source_mode": "on_demand", "file_transport": "binary",
        "api_version": "0.1.0", "runtime": "nodejs", "entrypoint": "dist/plugin.cjs",
        "icon": "dist/icon.png", "permissions": ["workflow.execute"],
        "tools": json.loads(files["tools.json"]),
        "sha256": {name: hashlib.sha256(data).hexdigest() for name, data in files.items()},
    }
    files["manifest.json"] = json.dumps(manifest, ensure_ascii=False, indent=2).encode()
    output.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(output, "w") as archive:
        for name, data in sorted(files.items()):
            info = zipfile.ZipInfo(name, date_time=(2026, 1, 1, 0, 0, 0))
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = 0o100600 << 16
            archive.writestr(info, data)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, default=ROOT / f"dist/plantuml-{VERSION}.secretary-plugin")
    build(parser.parse_args().output)

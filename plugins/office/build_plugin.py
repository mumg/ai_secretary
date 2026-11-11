"""Package the offline Office runtime after npm ci --ignore-scripts and npm run build."""
from __future__ import annotations
import argparse
import hashlib
import json
from pathlib import Path
import zipfile
HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
VERSION = json.loads((HERE / "package.json").read_text(encoding="utf-8"))["version"]
def build(output: Path) -> None:
    runtime_files = ["dist/resvg.wasm", "dist/Arimo.ttf"]
    files = {name: (HERE / name).read_bytes() for name in ("dist/plugin.cjs", "dist/build-info.json", "dist/THIRD_PARTY_NOTICES.txt", "tools.json", "assets/icon.png", "assets/NOTICE.md", *runtime_files)}
    files["sdk-LICENSE"] = (ROOT / "plugin-sdk/LICENSE").read_bytes()
    permissions = ["workflow.execute"]
    manifest = {"id": "microsoft_office", "label": "Office", "version": VERSION,
        "kind": "tools", "source_mode": "on_demand", "file_transport": "binary", "workspace_files": True,
        "runtime_files": runtime_files,
        "icon": "assets/icon.png", "api_version": "0.1.0", "runtime": "nodejs", "entrypoint": "dist/plugin.cjs", "permissions": permissions,
        "tools": json.loads((HERE / "tools.json").read_text(encoding="utf-8")),
        "file_readers": [{"tool_id": "extract_text", "extensions": [".docx", ".xlsx", ".pptx"],
            "mime_types": ["application/vnd.openxmlformats-officedocument.wordprocessingml.document",
                "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
                "application/vnd.openxmlformats-officedocument.presentationml.presentation"], "max_file_bytes": 16 << 20}],
        "sha256": {name: hashlib.sha256(data).hexdigest() for name, data in files.items()}}
    # Nested tool schemas belong to the bounded manifest, not its whitespace.
    # Keep this contract compact and fail here rather than at package install.
    manifest_raw = json.dumps(manifest, ensure_ascii=False, separators=(",", ":")).encode()
    if len(manifest_raw) > 65536:
        raise ValueError("Office manifest exceeds the 64 KiB plugin contract")
    files["manifest.json"] = manifest_raw
    output.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(output, "w", compression=zipfile.ZIP_DEFLATED) as archive:
        for name, data in sorted(files.items()):
            info = zipfile.ZipInfo(name, date_time=(2026, 1, 1, 0, 0, 0))
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = 0o100600 << 16
            archive.writestr(info, data)
if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", type=Path, default=ROOT / "dist" / f"office-{VERSION}.secretary-plugin")
    build(parser.parse_args().output)

"""Package the offline Office runtime after npm ci --ignore-scripts and npm run build."""
from __future__ import annotations
import argparse
import hashlib
import json
from pathlib import Path
import zipfile
HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
VERSION = json.loads((HERE / "package.json").read_text())["version"]
def build(output: Path) -> None:
    files = {name: (HERE / name).read_bytes() for name in ("dist/plugin.cjs", "dist/THIRD_PARTY_NOTICES.txt", "tools.json", "assets/icon.png", "assets/NOTICE.md")}
    files["sdk-LICENSE"] = (ROOT / "plugin-sdk/LICENSE").read_bytes()
    permissions = ["workflow.execute", "files.read", "files.write"]
    manifest = {"id": "microsoft_office", "label": "Microsoft Office", "version": VERSION,
        "icon": "assets/icon.png", "api_version": "0.1.0", "runtime": "nodejs", "entrypoint": "dist/plugin.cjs", "permissions": permissions,
        "source_capabilities": [{"id": "office", "label": "Документы, таблицы и презентации", "direct_connection": True,
            "source_mode": "on_demand", "permissions": permissions,
            "tools": json.loads((HERE / "tools.json").read_text()),
            "file_readers": [{"tool_id": "extract_text", "extensions": [".docx", ".xlsx", ".pptx"],
                "mime_types": ["application/vnd.openxmlformats-officedocument.wordprocessingml.document",
                    "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
                    "application/vnd.openxmlformats-officedocument.presentationml.presentation"], "max_file_bytes": 16 << 20}],
            "settings_fields": [{"id": "default_style", "label": "Стиль по умолчанию", "options": [
                {"value": "business", "label": "Деловой"}, {"value": "dark", "label": "Тёмный"}]}],
            "configuration_steps": [{"id": "style", "label": "Оформление", "fields": ["default_style"]}]}],
        "sha256": {name: hashlib.sha256(data).hexdigest() for name, data in files.items()}}
    files["manifest.json"] = json.dumps(manifest, ensure_ascii=False, indent=2).encode()
    output.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(output, "w", compression=zipfile.ZIP_DEFLATED) as archive:
        for name, data in sorted(files.items()):
            info = zipfile.ZipInfo(name, date_time=(2026, 1, 1, 0, 0, 0))
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = 0o100600 << 16
            archive.writestr(info, data)
if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", type=Path, default=ROOT / "dist" / f"microsoft-office-{VERSION}.secretary-plugin")
    build(parser.parse_args().output)

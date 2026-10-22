"""Build the self-contained Tabs plugin package from reviewed JS and SDK files."""

from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
VERSION = "1.5.3"
FILES = ("plugin.mjs", "sdk/index.mjs", "sdk/LICENSE", "assets/tabs-icon.png")


def build(output: Path) -> None:
    contents = {name: ((ROOT / "plugin-sdk" / Path(name).name) if name.startswith("sdk/") else (HERE / name)).read_bytes() for name in FILES}
    manifest = {
        "id": "tabs_new_services",
        "diagnostics": json.loads((ROOT / "plugin-sdk/diagnostics.json").read_text(encoding="utf-8"))["tabs_new_services"],
        "label": "Tabs: новые сервисы",
        "version": VERSION,
        "api_version": "0.1.0",
        "permissions": ["tasks.write"],
        "runtime": "nodejs",
        "entrypoint": "plugin.mjs",
        "icon": "assets/tabs-icon.png",
        "source_capabilities": [
            {"id": "approvals", "label": "Заявки Tabs", "permissions": ["tasks.write"],
             "configuration_steps": [
                 {"id": "cluster", "label": "Кластер продукта", "fields": ["cluster"]},
                 {"id": "authorization", "label": "Авторизация", "fields": ["api_key"]},
             ],
             "settings_fields": [
                 {"id": "cluster", "label": "Кластер продукта", "secret": False, "required": True},
                 {"id": "api_key", "label": "API_KEY Tabs", "secret": True, "required": True},
             ]},
        ],
        "sha256": {name: hashlib.sha256(data).hexdigest() for name, data in contents.items()},
    }
    output.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(output, "w") as archive:
        for name, data in {"manifest.json": (json.dumps(manifest, ensure_ascii=False, separators=(",", ":")) + "\n").encode(), **contents}.items():
            info = zipfile.ZipInfo(name, date_time=(2026, 1, 1, 0, 0, 0))
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = 0o100600 << 16
            archive.writestr(info, data)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, default=ROOT / f"dist/tabs-new-services-{VERSION}.secretary-plugin")
    args = parser.parse_args()
    build(args.output)
    print(args.output)

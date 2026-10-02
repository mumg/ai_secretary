"""Build the self-contained Tabs plugin package from reviewed JS and SDK files."""

from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
FILES = ("plugin.mjs", "sdk/index.mjs", "sdk/LICENSE")


def build(output: Path) -> None:
    contents = {name: (HERE / name).read_bytes() for name in FILES}
    manifest = {
        "id": "tabs_new_services",
        "label": "Tabs: новые сервисы",
        "version": "1.2.0",
        "api_version": "0.1.0",
        "permissions": ["tasks.write", "auth.interactive"],
        "runtime": "nodejs",
        "entrypoint": "plugin.mjs",
        "adopt_source_id": "mts-tabs-new-services-sales",
        "auth_flows": [{
            "id": "corporate_sso",
            "label": "Войти через SSO",
            "start_url": "https://tabs.mts.ru/workbench",
            "capture": {"kind": "local_storage_token", "origin": "https://tabs.mts.ru",
                        "storage_key": "auth-token", "token_field": "token"},
            "verification": {"url": "https://tabs.mts.ru/nest/v1/datasheets/dstnDMrn5AA7AWGZa3/dataPack",
                             "json_path": "data.snapshot.datasheetId", "equals": "dstnDMrn5AA7AWGZa3"},
            "credential_field": "authorization", "cookie_field": "cookie", "value_prefix": "Bearer ",
        }],
        "settings_fields": [
            {"id": "cluster", "label": "Кластер продукта", "secret": False},
            {"id": "cookie", "label": "Cookie Tabs", "secret": True, "hidden": True},
            {"id": "authorization", "label": "Authorization Tabs", "secret": True, "hidden": True},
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
    parser.add_argument("--output", type=Path, default=ROOT / "dist/tabs-new-services.secretary-plugin")
    args = parser.parse_args()
    build(args.output)
    print(args.output)

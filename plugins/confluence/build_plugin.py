"""Build a self-contained Confluence source plugin from reviewed code and SDK."""

from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
VERSION = "1.2.6"


def build(output: Path) -> None:
    files = {
        "plugin.mjs": (HERE / "plugin.mjs").read_bytes(),
        "managed-pat.mjs": (HERE / "managed-pat.mjs").read_bytes(),
        "sdk/index.mjs": (HERE / "sdk/index.mjs").read_bytes(),
        "sdk/LICENSE": (HERE / "sdk/LICENSE").read_bytes(),
        "assets/icon.png": (HERE / "assets/icon.png").read_bytes(),
        "assets/NOTICE.md": (HERE / "assets/NOTICE.md").read_bytes(),
    }
    manifest = {
        "id": "confluence_resources",
        "label": "Confluence",
        "version": VERSION,
        "icon": "assets/icon.png",
        "api_version": "0.1.0",
        "runtime": "nodejs",
        "entrypoint": "plugin.mjs",
        "permissions": ["resources.read", "auth.interactive"],
        "source_capabilities": [{
            "id": "pages",
            "label": "Страницы Confluence",
            "permissions": ["resources.read", "auth.interactive"],
            "settings_fields": [
                {"id": "base_url", "label": "Confluence URL", "required": True},
                {"id": "auth_type", "label": "Тип авторизации", "required": True, "options": [
                    {"value": "pat", "label": "Персональный токен"},
                    {"value": "cloud_token", "label": "Email и API-токен Cloud"},
                    {"value": "sso", "label": "SSO"},
                ]},
                {"id": "api_email", "label": "Email Atlassian", "required": True, "when": {"field": "auth_type", "equals": "cloud_token"}},
                {"id": "api_token", "label": "API-токен Cloud", "secret": True, "required": True, "when": {"field": "auth_type", "equals": "cloud_token"}},
                {"id": "personal_token", "label": "Персональный токен", "secret": True, "required": True, "when": {"field": "auth_type", "equals": "pat"}},
                {"id": "managed_pat", "label": "Токен после SSO", "secret": True, "hidden": True, "required": True, "when": {"field": "auth_type", "equals": "sso"}},
                {"id": "managed_pat_issued_at", "label": "Дата выдачи токена", "hidden": True, "when": {"field": "auth_type", "equals": "sso"}},
                {"id": "managed_pat_id", "label": "Идентификатор токена", "hidden": True, "when": {"field": "auth_type", "equals": "sso"}},
            ],
            "configuration_steps": [
                {"id": "connection", "label": "Подключение и авторизация", "fields": ["base_url", "auth_type"]},
                {"id": "cloud", "label": "Учётные данные Cloud", "fields": ["api_email", "api_token"], "when": {"field": "auth_type", "equals": "cloud_token"}},
                {"id": "pat", "label": "Персональный токен", "fields": ["personal_token"], "when": {"field": "auth_type", "equals": "pat"}},
                {"id": "sso", "label": "Корпоративный вход", "auth_flow": "corporate_sso", "when": {"field": "auth_type", "equals": "sso"}},
            ],
            "auth_flows": [{
                "when": {"field": "auth_type", "equals": "sso"},
                "id": "corporate_sso", "label": "Войти через SSO",
                "start_url_setting": "base_url", "verify_path": "/rest/api/user/current",
                "capture": {"kind": "browser_pat"}, "credential_field": "managed_pat",
                "pat_issued_field": "managed_pat_issued_at", "pat_id_field": "managed_pat_id",
            }],
            "resource_rules": [{
                "url_setting": "base_url",
                "pattern": r'''(?:pages/viewpage[.]action[?]pageId=[0-9]+|spaces/[^/]+/pages/[0-9]+(?:/[^\s<>"']*)?|display/[^/]+/[^\s<>"']+)''',
                "type": "document",
                "operations": ["availability", "get", "search"],
            }],
        }],
        "sha256": {name: hashlib.sha256(data).hexdigest() for name, data in files.items()},
    }
    output.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(output, "w") as archive:
        for name, data in {"manifest.json": (json.dumps(manifest, ensure_ascii=False, separators=(",", ":")) + "\n").encode(), **files}.items():
            info = zipfile.ZipInfo(name, date_time=(2026, 1, 1, 0, 0, 0))
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = 0o100600 << 16
            archive.writestr(info, data)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, default=ROOT / f"dist/confluence-{VERSION}.secretary-plugin")
    args = parser.parse_args()
    build(args.output)
    print(args.output)

"""Build a self-contained Confluence source plugin from reviewed code and SDK."""

from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
STATUS_METRICS = [{'key': 'source_events', 'label': 'Записей', 'format': 'integer', 'summary': True},
 {'key': 'source_pending', 'label': 'Ожидают анализа', 'format': 'integer', 'summary': True},
 {'key': 'source_tasks_active', 'label': 'Активных задач', 'format': 'integer', 'summary': True},
 {'key': 'source_threads', 'label': 'Переписок', 'format': 'integer', 'summary': False},
 {'key': 'source_events_24h', 'label': 'Новых за сутки', 'format': 'integer', 'summary': False},
 {'key': 'source_failed', 'label': 'Ошибок анализа', 'format': 'integer', 'summary': False},
 {'key': 'source_tasks', 'label': 'Задач', 'format': 'integer', 'summary': False},
 {'key': 'source_meeting_results', 'label': 'Итогов встреч', 'format': 'integer', 'summary': False}]

VERSION = "1.2.12"


def build(output: Path) -> None:
    files = {
        "plugin.mjs": (HERE / "plugin.mjs").read_bytes(),
        "sdk/index.mjs": (ROOT / "plugin-sdk/index.mjs").read_bytes(),
        "sdk/LICENSE": (ROOT / "plugin-sdk/LICENSE").read_bytes(),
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
        "permissions": ["resources.read"],
        "source_capabilities": [{
            "status_metrics": STATUS_METRICS,
            "id": "pages",
            "label": "Страницы Confluence",
            "permissions": ["resources.read"],
            "settings_fields": [
                {"id": "base_url", "label": "Confluence URL", "required": True},
                {"id": "auth_type", "label": "Тип авторизации", "required": True, "options": [
                    {"value": "pat", "label": "Персональный токен"},
                    {"value": "cloud_token", "label": "Email и API-токен Cloud"},
                ]},
                {"id": "api_email", "label": "Email Atlassian", "required": True, "when": {"field": "auth_type", "equals": "cloud_token"}},
                {"id": "api_token", "label": "API-токен Cloud", "secret": True, "required": True, "when": {"field": "auth_type", "equals": "cloud_token"}},
                {"id": "personal_token", "label": "Персональный токен", "secret": True, "required": True, "when": {"field": "auth_type", "equals": "pat"}},
            ],
            "configuration_steps": [
                {"id": "connection", "label": "Подключение и авторизация", "fields": ["base_url", "auth_type"]},
                {"id": "cloud", "label": "Учётные данные Cloud", "fields": ["api_email", "api_token"], "when": {"field": "auth_type", "equals": "cloud_token"}},
                {"id": "pat", "label": "Персональный токен", "fields": ["personal_token"], "when": {"field": "auth_type", "equals": "pat"}},
            ],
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

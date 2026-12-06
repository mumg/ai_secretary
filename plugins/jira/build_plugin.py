"""Build a self-contained Jira source plugin from reviewed code and SDK."""

from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
STATUS_METRICS = [{'key': 'assigned_tasks', 'label': 'Назначенных задач', 'format': 'integer', 'summary': True},
 {'key': 'source_events', 'label': 'Записей', 'format': 'integer', 'summary': False},
 {'key': 'source_pending', 'label': 'Ожидают анализа', 'format': 'integer', 'summary': False},
 {'key': 'source_tasks_active', 'label': 'Активных задач', 'format': 'integer', 'summary': False},
 {'key': 'source_threads', 'label': 'Переписок', 'format': 'integer', 'summary': False},
 {'key': 'source_events_24h', 'label': 'Новых за сутки', 'format': 'integer', 'summary': False},
 {'key': 'source_failed', 'label': 'Ошибок анализа', 'format': 'integer', 'summary': False},
 {'key': 'source_tasks', 'label': 'Задач', 'format': 'integer', 'summary': False},
 {'key': 'source_meeting_results', 'label': 'Итогов встреч', 'format': 'integer', 'summary': False}]

VERSION = "1.2.25"
RULE = {
    "url_setting": "base_url",
    "pattern": r"(?:browse/[A-Za-z][A-Za-z0-9_]*-[0-9]+|jira/software/projects/[^/]+/issues/[A-Za-z][A-Za-z0-9_]*-[0-9]+)\b",
    "type": "task",
    "operations": ["availability", "get", "search"],
}


def capability(identifier: str, label: str, fields: list[dict], data_center: bool) -> dict:
    methods = [{"value": "pat", "label": "Персональный токен"}] if data_center else [{"value": "cloud_token", "label": "Email и API-токен"}]
    method = "pat" if data_center else "cloud_token"
    for field in fields:
        field["when"] = {"field": "auth_type", "equals": method}
        field["required"] = True
    result = {
        "direct_connection": True,
        "status_metrics": STATUS_METRICS,
        "id": identifier,
        "label": label,
        "permissions": ["resources.read", "tasks.write", "workflow.execute", "files.read", "notifications.write"],
        "settings_fields": [
            {"id": "base_url", "label": "Адрес Jira (HTTPS)", "required": True},
            {"id": "auth_type", "label": "Тип авторизации", "required": True, "options": methods},
            *fields,
            {"id":"project_mappings","label":"Проекты Jira","table":True,"project_mapping":True,"catalog_handler":"catalog.mjs"},
            {"id": "allowed_statuses", "label": "Статусы задач для назначения", "table": True},
        ],
        "resource_rules": [RULE],
        "tools": json.loads((HERE / "tools.json").read_text()),
        "configuration_steps": [
            {"id": "connection", "label": "Подключение и авторизация", "fields": ["base_url", "auth_type"]},
            {"id": "credentials", "label": "Учётные данные", "fields": [f["id"] for f in fields if not f.get("hidden")], "when": {"field": "auth_type", "equals": method}},
        ],
    }
    result["configuration_steps"].append({"id": "assignments", "label": "Назначенные задачи", "fields": ["allowed_statuses","project_mappings"]})
    return result


def build(output: Path) -> None:
    files = {
        "plugin.mjs": (HERE / "plugin.mjs").read_bytes(),
        "catalog.mjs": (HERE / "catalog.mjs").read_bytes(),
        "sdk/index.mjs": (ROOT / "plugin-sdk/index.mjs").read_bytes(),
        "sdk/LICENSE": (ROOT / "plugin-sdk/LICENSE").read_bytes(),
        "assets/icon.png": (HERE / "assets/icon.png").read_bytes(),
        "assets/NOTICE.md": (HERE / "assets/NOTICE.md").read_bytes(),
    }
    for name in ["http.mjs", "management.mjs", "subscriptions.mjs", "tools.json"]:
        files[name] = (HERE / name).read_bytes()
    for name in ["tools.mjs", "workspace.mjs"]:
        files["sdk/" + name] = (ROOT / "plugin-sdk" / name).read_bytes()
    manifest = {
        "id": "jira_resources", "diagnostics": json.loads((ROOT / "plugin-sdk/diagnostics.json").read_text(encoding="utf-8"))["jira_resources"],
        "label": "Jira",
        "version": VERSION,
        "icon": "assets/icon.png",
        "api_version": "0.1.0",
        "runtime": "nodejs",
        "entrypoint": "plugin.mjs",
        "permissions": ["resources.read", "tasks.write", "workflow.execute", "files.read", "notifications.write"],
        "source_capabilities": [
            capability("cloud", "Jira Cloud", [
                {"id": "api_email", "label": "Email Atlassian", "required": True},
                {"id": "api_token", "label": "API-токен", "secret": True, "required": True},
            ], False),
            capability("data_center", "Jira Data Center", [
                {"id": "api_token", "label": "Персональный токен", "secret": True},
            ], True),
        ],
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
    parser.add_argument("--output", type=Path, default=ROOT / f"dist/jira-{VERSION}.secretary-plugin")
    args = parser.parse_args()
    build(args.output)
    print(args.output)

"""Build a self-contained Jira source plugin from reviewed code and SDK."""

from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
VERSION = "1.2.5"
RULE = {
    "url_setting": "base_url",
    "pattern": r"(?:browse/[A-Za-z][A-Za-z0-9_]*-[0-9]+|jira/software/projects/[^/]+/issues/[A-Za-z][A-Za-z0-9_]*-[0-9]+)\b",
    "type": "task",
    "operations": ["availability", "get", "search"],
}


def capability(identifier: str, label: str, fields: list[dict], sso: bool) -> dict:
    methods = [{"value": "pat", "label": "Персональный токен"}, {"value": "sso", "label": "SSO"}] if sso else [{"value": "cloud_token", "label": "Email и API-токен"}]
    method = "pat" if sso else "cloud_token"
    for field in fields:
        field["when"] = {"field": "auth_type", "equals": "sso" if field["id"].startswith("managed_pat") else method}
        field["required"] = field["id"] not in ("managed_pat_issued_at", "managed_pat_id")
    result = {
        "id": identifier,
        "label": label,
        "permissions": ["resources.read", "tasks.write", "auth.interactive"] if sso else ["resources.read", "tasks.write"],
        "settings_fields": [
            {"id": "base_url", "label": "Адрес Jira (HTTPS)", "required": True},
            {"id": "auth_type", "label": "Тип авторизации", "required": True, "options": methods},
            *fields,
            {"id": "allowed_statuses", "label": "Статусы задач для назначения", "table": True},
        ],
        "resource_rules": [RULE],
        "configuration_steps": [
            {"id": "connection", "label": "Подключение и авторизация", "fields": ["base_url", "auth_type"]},
            {"id": "credentials", "label": "Учётные данные", "fields": [f["id"] for f in fields if not f.get("hidden")], "when": {"field": "auth_type", "equals": method}},
        ],
    }
    if sso:
        result["auth_flows"] = [{
            "when": {"field": "auth_type", "equals": "sso"},
            "id": "corporate_sso", "label": "Войти через SSO",
            "start_url_setting": "base_url", "verify_path": "/rest/api/2/myself",
            "capture": {"kind": "browser_pat"}, "credential_field": "managed_pat",
            "pat_issued_field": "managed_pat_issued_at", "pat_id_field": "managed_pat_id",
        }]
        result["configuration_steps"].append({"id": "sso", "label": "Корпоративный вход", "auth_flow": "corporate_sso", "when": {"field": "auth_type", "equals": "sso"}})
    result["configuration_steps"].append({"id": "assignments", "label": "Назначенные задачи", "fields": ["allowed_statuses"]})
    return result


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
        "id": "jira_resources",
        "label": "Jira",
        "version": VERSION,
        "icon": "assets/icon.png",
        "api_version": "0.1.0",
        "runtime": "nodejs",
        "entrypoint": "plugin.mjs",
        "permissions": ["resources.read", "tasks.write", "auth.interactive"],
        "source_capabilities": [
            capability("cloud", "Jira Cloud", [
                {"id": "api_email", "label": "Email Atlassian", "required": True},
                {"id": "api_token", "label": "API-токен", "secret": True, "required": True},
            ], False),
            capability("data_center", "Jira Data Center", [
                {"id": "api_token", "label": "Персональный токен", "secret": True},
                {"id": "managed_pat", "label": "Токен после SSO", "secret": True, "hidden": True},
                {"id": "managed_pat_issued_at", "label": "Дата выдачи токена", "hidden": True},
                {"id": "managed_pat_id", "label": "Идентификатор токена", "hidden": True},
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

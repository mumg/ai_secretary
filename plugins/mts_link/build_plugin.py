"""Build the MTS Link meeting source plugin."""

from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
STATUS_METRICS = [{'key': 'transcripts_created',
  'label': 'Добавлено транскриптов',
  'format': 'integer',
  'summary': True},
 {'key': 'messages_created', 'label': 'Добавлено сообщений', 'format': 'integer', 'summary': True},
 {'key': 'chats_checked', 'label': 'Проверено чатов', 'format': 'integer', 'summary': True},
 {'key': 'available_channels', 'label': 'Доступных каналов', 'format': 'integer', 'summary': True},
 {'key': 'source_events', 'label': 'Записей', 'format': 'integer', 'summary': False},
 {'key': 'source_pending', 'label': 'Ожидают анализа', 'format': 'integer', 'summary': False},
 {'key': 'source_tasks_active', 'label': 'Активных задач', 'format': 'integer', 'summary': False},
 {'key': 'source_threads', 'label': 'Переписок', 'format': 'integer', 'summary': False},
 {'key': 'source_events_24h', 'label': 'Новых за сутки', 'format': 'integer', 'summary': False},
 {'key': 'source_failed', 'label': 'Ошибок анализа', 'format': 'integer', 'summary': False},
 {'key': 'source_tasks', 'label': 'Задач', 'format': 'integer', 'summary': False},
 {'key': 'source_meeting_results', 'label': 'Итогов встреч', 'format': 'integer', 'summary': False}]

VERSION = "1.2.20"


def build(output: Path) -> None:
    files = {name: ((ROOT / "plugin-sdk" / Path(name).name) if name.startswith("sdk/") else (HERE / name)).read_bytes() for name in (
        "plugin.mjs", "auth.mjs", "chat.mjs", "tools.mjs", "tools.json", "sdk/tools.mjs", "sdk/workspace.mjs", "sdk/index.mjs", "sdk/LICENSE",
        "sdk/person-names.mjs", "sdk/person-name-rules.json", "sdk/person-name-gender.json",
        "sdk/person-name-rules.LICENSE", "sdk/person-name-rules.NOTICE.md",
        "assets/icon.png", "assets/NOTICE.md",
    )}
    manifest = {
        "id": "mts_link_meetings", "label": "МТС Линк", "version": VERSION,
        "icon": "assets/icon.png",
        "api_version": "0.1.0", "runtime": "nodejs", "entrypoint": "plugin.mjs",
        "diagnostics": json.loads((ROOT / "plugin-sdk/diagnostics.json").read_text(encoding="utf-8"))["mts_link_meetings"],
        "permissions": ["meetings.write", "conversations.write", "auth.interactive", "workflow.execute"],
        "source_capabilities": [{
            "direct_connection": True,
            "tools": json.loads((HERE / "tools.json").read_text(encoding="utf-8")),
            "status_metrics": STATUS_METRICS,
            "id": "transcripts", "label": "Встречи и чаты",
            "permissions": ["meetings.write", "conversations.write", "auth.interactive", "workflow.execute"],
            "settings_fields": [
                {"id": "base_url", "label": "URL шлюза МТС Линк", "required": True},
                {"id": "access_token", "label": "Access token", "required": True, "secret": True, "hidden": True},
                {"id": "refresh_token", "label": "Refresh token", "secret": True, "hidden": True, "required": True},
                {"id": "poll_interval_seconds", "label": "Интервал опроса, секунд"},
                {"id": "initial_sync_days", "label": "Глубина начальной загрузки, дней"},
                {"id": "monitor_personal_chats", "label": "Отслеживать личные чаты", "options": [{"value": "yes", "label": "Да"}, {"value": "no", "label": "Нет"}]},
                {"id": "channel_ids", "label": "Legacy channels", "hidden": True},
                {"id": "chat_projects", "label": "Чаты и пространства", "multiline": True},
            ],
            "auth_flows": [{
                "id": "corporate_sso", "label": "Войти через SSO",
                "start_url": "https://gw.mts-link.ru/sso/",
                "start_url_callback_param": "returnUrl",
                "exchange_path": "/api/v1/admin/plugin-auth/{plugin}/exchange",
                "handler": "auth.mjs", "identity_label": "Рабочий email",
                "extra_credential_fields": ["refresh_token"],
                "capture": {"kind": "response_location_query", "origin": "https://gw.mts-link.ru",
                            "callback_url": "mtslink://mobile/login", "parameter": "authCode"},
                "verification": {}, "credential_field": "access_token",
            }],
            "configuration_steps": [
                {"id": "connection", "label": "Подключение МТС Линк",
                 "fields": ["base_url", "poll_interval_seconds", "initial_sync_days"]},
                {"id": "corporate_sso", "label": "Корпоративный вход", "auth_flow": "corporate_sso"},
                {"id": "chats", "label": "Чаты и каналы",
                 "fields": ["monitor_personal_chats", "chat_projects"]},
            ],
        }],
        "sha256": {name: hashlib.sha256(data).hexdigest() for name, data in files.items()},
    }
    output.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(output, "w") as archive:
        payload = {"manifest.json": (json.dumps(manifest, ensure_ascii=False, separators=(",", ":")) + "\n").encode(), **files}
        for name, data in payload.items():
            entry = zipfile.ZipInfo(name, date_time=(2026, 1, 1, 0, 0, 0))
            entry.compress_type = zipfile.ZIP_DEFLATED
            entry.external_attr = 0o100600 << 16
            archive.writestr(entry, data)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, default=ROOT / f"dist/mts-link-{VERSION}.secretary-plugin")
    args = parser.parse_args()
    build(args.output)
    print(args.output)

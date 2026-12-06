"""Build the GitLab source plugin from reviewed code and its SDK."""
from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
STATUS_METRICS = [{'key': 'assigned_issues', 'label': 'Назначенных задач', 'format': 'integer', 'summary': True},
 {'key': 'assigned_merge_requests',
  'label': 'Назначенных merge request',
  'format': 'integer',
  'summary': True},
 {'key': 'projects_done', 'label': 'Проверено проектов', 'format': 'integer', 'summary': True},
 {'key': 'projects_total', 'label': 'Всего проектов', 'format': 'integer', 'summary': True},
 {'key': 'source_events', 'label': 'Записей', 'format': 'integer', 'summary': False},
 {'key': 'source_pending', 'label': 'Ожидают анализа', 'format': 'integer', 'summary': False},
 {'key': 'source_tasks_active', 'label': 'Активных задач', 'format': 'integer', 'summary': False},
 {'key': 'source_threads', 'label': 'Переписок', 'format': 'integer', 'summary': False},
 {'key': 'source_events_24h', 'label': 'Новых за сутки', 'format': 'integer', 'summary': False},
 {'key': 'source_failed', 'label': 'Ошибок анализа', 'format': 'integer', 'summary': False},
 {'key': 'source_tasks', 'label': 'Задач', 'format': 'integer', 'summary': False},
 {'key': 'source_meeting_results', 'label': 'Итогов встреч', 'format': 'integer', 'summary': False}]

VERSION = "1.1.12"


def build(output: Path) -> None:
    files = {name: ((ROOT / "plugin-sdk" / Path(name).name) if name.startswith("sdk/") else (HERE / name)).read_bytes() for name in (
        "plugin.mjs", "workflow.mjs", "gitlab.mjs", "catalog.mjs", "repository.mjs", "repository-tools.json", "sdk/index.mjs", "sdk/tools.mjs", "sdk/workspace.mjs", "sdk/LICENSE",
        "assets/icon.png", "assets/NOTICE.md",
    )}
    capability = {
        "status_metrics": STATUS_METRICS,
        "connection_check": "catalog.mjs",
        "source_mode": "poll",
        "id": "assignments", "label": "Назначения GitLab",
        "permissions": ["tasks.write", "llm.analyze", "documents.extract", "workflow.submit", "workflow.execute"],
        "tools": json.loads(files["repository-tools.json"]),
        "delete_imported_data_on_delete": True,
        "settings_fields": [
            {"id": "base_url", "label": "GitLab URL", "required": True},
            {"id": "api_token", "label": "Личный маркер доступа (PAT)", "secret": True, "required": True},
            {"id": "project_ids", "label": "Проекты", "table": True,
             "catalog_handler": "catalog.mjs", "project_mapping": True},
            {"id": "group_ids", "label": "Группы (включая подгруппы)", "table": True,
             "catalog_handler": "catalog.mjs", "project_mapping": True},
            {"id": "initial_sync_days", "label": "Глубина начальной загрузки, дней", "required": True,
             "integer_min": 1, "integer_max": 3650},
            {"id": "poll_interval_seconds", "label": "Интервал синхронизации, секунд", "required": True,
             "integer_min": 30, "integer_max": 86400},
        ],
        "configuration_steps": [
            {"id": "connection", "label": "Подключение", "fields": ["base_url", "api_token"]},
            {"id": "projects", "label": "Проекты и группы", "fields": ["group_ids", "project_ids"]},
            {"id": "sync", "label": "Синхронизация", "fields": ["initial_sync_days", "poll_interval_seconds"]},
        ],
    }
    manifest = {
        "id": "gitlab_resources", "diagnostics": json.loads((ROOT / "plugin-sdk/diagnostics.json").read_text(encoding="utf-8"))["gitlab_resources"], "label": "GitLab", "version": VERSION,
        "icon": "assets/icon.png", "api_version": "0.1.0", "runtime": "nodejs",
        "entrypoint": "plugin.mjs", "permissions": ["tasks.write", "llm.analyze", "documents.extract", "workflow.submit", "workflow.execute"],
        "source_capabilities": [capability],
        "analysis_types": [
            {"id": "gitlab_issue_review", "label": "GitLab: анализ задачи",
             "description": "Резюме, план действий, требования и вопросы по назначенной задаче."},
        ],
        "sha256": {name: hashlib.sha256(data).hexdigest() for name, data in files.items()},
    }
    output.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(output, "w") as archive:
        for name, data in {"manifest.json": (json.dumps(manifest, ensure_ascii=False, separators=(",", ":")) + "\n").encode(), **files}.items():
            entry = zipfile.ZipInfo(name, date_time=(2026, 1, 1, 0, 0, 0))
            entry.compress_type = zipfile.ZIP_DEFLATED
            entry.external_attr = 0o100600 << 16
            archive.writestr(entry, data)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, default=ROOT / f"dist/gitlab-{VERSION}.secretary-plugin")
    args = parser.parse_args()
    build(args.output)
    print(args.output)

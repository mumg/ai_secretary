"""Build the provider-independent MR review workflow."""
import argparse
import hashlib
import json
from pathlib import Path
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
VERSION = "1.0.3"


def build(output):
    files = {"assets/icon.png": (HERE / "assets/icon.png").read_bytes(),
             "plugin.mjs": (HERE / "plugin.mjs").read_bytes(),
             "review-process.json": (HERE / "review-process.json").read_bytes(),
             "sdk/index.mjs": (ROOT / "plugin-sdk/index.mjs").read_bytes(),
             "sdk/LICENSE": (ROOT / "plugin-sdk/LICENSE").read_bytes()}
    manifest = {"id": "mr_review_workflow", "diagnostics": json.loads((ROOT / "plugin-sdk/diagnostics.json").read_text(encoding="utf-8"))["mr_review_workflow"], "label": "Ревью изменений кода", "kind": "workflow",
                "icon": "assets/icon.png",
                "version": VERSION, "api_version": "0.1.0", "runtime": "nodejs", "entrypoint": "plugin.mjs",
                "permissions": ["workflow.execute", "llm.analyze"],
                "workflow_definitions": [json.loads(files["review-process.json"])],
                "analysis_types": [{"id": "code_review", "label": "Workflow: ревью изменений кода"}],
                "sha256": {name: hashlib.sha256(data).hexdigest() for name, data in files.items()}}
    output.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(output, "w") as archive:
        for name, data in {"manifest.json": json.dumps(manifest, ensure_ascii=False).encode(), **files}.items():
            info = zipfile.ZipInfo(name, date_time=(2026, 1, 1, 0, 0, 0))
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = 0o100600 << 16
            archive.writestr(info, data)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, default=ROOT / f"dist/mr-workflow-{VERSION}.secretary-plugin")
    build(parser.parse_args().output)

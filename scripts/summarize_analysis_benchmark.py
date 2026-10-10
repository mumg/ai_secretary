#!/usr/bin/env python3
"""Print aggregate measurements from private live-analysis result files."""

import json
import sys
from pathlib import Path


def main() -> int:
    if len(sys.argv) < 2:
        print("Usage: summarize_analysis_benchmark.py PRIVATE_RESULTS.json [...]", file=sys.stderr)
        return 2
    print("provider\tcase\tmode\tsuccess\tpartial\tseconds\tfirst content\tHTTP\ttimeouts\tlimits\tnote coverage\tanswer chars\ttasks\tassignment eligible\tsteps\tdraft chars")
    for name in sys.argv[1:]:
        for row in json.loads(Path(name).read_text(encoding="utf-8")):
            coverage = row.get("coverage") or row.get("document_note_coverage") or {}
            answer = row.get("answer") or {}
            fields = [
                row.get("provider", ""), row.get("case", ""), row.get("mode", ""),
                "yes" if row.get("success") else "no", "yes" if row.get("partial_answer") else "no", f"{row.get('seconds', 0):.1f}",
                row.get("first_content_seconds", ""), row.get("http_requests", "?"), row.get("timeouts", "?"),
                row.get("token_limits", "?"),
                f"{coverage.get('matched', 0)}/{coverage.get('total', 0)}",
                len(answer.get("answer", answer.get("summary", ""))) if isinstance(answer, dict) else 0,
                len(answer.get("tasks", [])) if isinstance(answer, dict) else 0,
                row.get("assignment_eligible", ""),
                row.get("completed_steps", ""), row.get("draft_characters", ""),
            ]
            print("\t".join(map(str, fields)))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

#!/usr/bin/env python3
"""Observe only a disposable chat-eval database; never print prompts or keys."""
import argparse
import datetime
import json
from pathlib import Path
import subprocess
import time

ROOT = Path(__file__).resolve().parents[1]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--state', type=Path, default=ROOT / 'dist/chat-eval/state.json')
    state = json.loads(parser.parse_args().state.read_text())
    if '/chat_eval?' not in state['dsn']:
        parser.error('The observer only accepts the disposable chat_eval database')
    psql = str(Path(state['postgres_bin']) / 'psql')
    out = Path(state['artifacts'])
    seen = {}

    def sql(query):
        result = subprocess.run([psql, state['dsn'], '-Atqc', query],
                                text=True, capture_output=True)
        # A test may drop its schema between discovery and this read.
        return result.stdout.strip() if result.returncode == 0 else ''

    with (out / 'model-requests.ndjson').open('a', buffering=1) as stream:
        while not (out / 'stop-monitor').exists():
            schemas = sql("SELECT nspname FROM pg_namespace WHERE nspname LIKE 'go_test_%' ORDER BY nspname").splitlines()
            for schema in schemas:
                if not schema.replace('_', '').isalnum():
                    continue
                raw = sql(f'''SELECT COALESCE(json_agg(x),'[]') FROM (
                    SELECT id,model,request_type,phase,outcome,input_tokens,
                      output_tokens,input_tokens_estimated,output_tokens_estimated,
                      wait_ms,duration_ms,started_at,finished_at
                    FROM "{schema}".llm_recent_requests ORDER BY id) x''')
                if not raw:
                    continue
                for row in json.loads(raw):
                    key = (schema, row['id'])
                    signature = (row['phase'], row['outcome'],
                                 (row.get('output_tokens') or 0) // 500)
                    if seen.get(key) == signature:
                        continue
                    seen[key] = signature
                    row['schema'] = schema
                    row['observed_at'] = datetime.datetime.now(datetime.timezone.utc).isoformat()
                    stream.write(json.dumps(row, ensure_ascii=False) + '\n')
                    fields = ('id', 'model', 'request_type', 'phase', 'outcome', 'output_tokens')
                    print(json.dumps({key: row[key] for key in fields}, ensure_ascii=False), flush=True)
            time.sleep(2)


if __name__ == '__main__':
    main()

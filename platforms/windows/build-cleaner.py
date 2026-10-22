#!/usr/bin/env python3
"""Build the standalone Windows recovery cleaner without building the installer."""
from __future__ import annotations
import argparse
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / 'dist/windows/cleaner'

def identity(build_id: str) -> tuple[str, str]:
    version = (ROOT / 'version').read_text(encoding='utf-8').strip()
    if not re.fullmatch(r'\d+\.\d+\.\d+', version):
        raise ValueError('Invalid root version')
    if not re.fullmatch(r'[a-zA-Z0-9][a-zA-Z0-9.-]{0,79}', build_id):
        raise ValueError('Invalid cleaner build identifier')
    return f'{version}+cleaner.{build_id}', f'AI-Secretary-Cleaner-{version}-{build_id}-windows-x64.exe'

def build(build_id: str) -> Path:
    version, name = identity(build_id)
    OUT.mkdir(parents=True, exist_ok=True)
    output = OUT / name
    env = {**os.environ, 'GOOS': 'windows', 'GOARCH': 'amd64', 'CGO_ENABLED': '0'}
    subprocess.run(['go', 'build', '-trimpath', '-buildvcs=false', '-ldflags',
                    f'-s -w -X main.version={version}', '-o', str(output), './cmd/secretary-cleaner'],
                   cwd=ROOT / 'platforms/windows', env=env, check=True)
    with output.open('rb') as stream:
        digest = hashlib.file_digest(stream, 'sha256').hexdigest()
    (OUT / 'SHA256SUMS').write_text(f'{digest}  {name}\n', encoding='utf-8')
    print(json.dumps({'version': version, 'path': str(output), 'sha256': digest}))
    return output

def verify(build_id: str) -> None:
    _, name = identity(build_id)
    output = OUT / name
    with output.open('rb') as stream:
        digest = hashlib.file_digest(stream, 'sha256').hexdigest()
    if (OUT / 'SHA256SUMS').read_text(encoding='utf-8') != f'{digest}  {name}\n':
        raise ValueError('Cleaner checksum mismatch')

if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--build-id', default='dev.' + datetime.now(timezone.utc).strftime('%Y%m%d%H%M%S'))
    parser.add_argument('--verify', action='store_true')
    args = parser.parse_args()
    verify(args.build_id) if args.verify else build(args.build_id)

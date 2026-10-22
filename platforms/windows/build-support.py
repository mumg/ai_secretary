#!/usr/bin/env python3
"""Build content-blind Windows support, operator CLI and Linux HTTPS relay backend."""
import argparse
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import zipfile

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / 'dist/windows/support'
PUBLIC_OUT = ROOT / 'dist/windows/support-public'

def build(build_id):
    if not re.fullmatch(r'[a-zA-Z0-9][a-zA-Z0-9.-]{0,79}', build_id):
        raise ValueError('Invalid build identifier')
    base = (ROOT / 'version').read_text().strip()
    if not re.fullmatch(r'\d+\.\d+\.\d+', base):
        raise ValueError('Invalid root version')
    version = f'{base}+support.{build_id}'
    OUT.mkdir(parents=True, exist_ok=True)
    outputs = []
    for goos, arch, command, name in [
        ('windows', 'amd64', 'secretary-support', f'AI-Secretary-Support-{base}-{build_id}-windows-x64.exe'),
        ('windows', 'amd64', 'secretary-diagnose', f'AI-Secretary-Diagnose-{base}-{build_id}-windows-x64.exe'),
        ('linux', 'amd64', 'support-relay', 'ai-secretary-support-relay-linux-amd64'),
        ('darwin', 'arm64', 'secretary-diagnose', 'ai-secretary-diagnose-macos-arm64'),
        ('linux', 'amd64', 'secretary-diagnose', 'ai-secretary-diagnose-linux-amd64'),
    ]:
        output = OUT / name
        subprocess.run(['go', 'build', '-trimpath', '-buildvcs=false', '-ldflags',
                        f'-s -w -X main.version={version}', '-o', str(output), f'./cmd/{command}'],
                       cwd=ROOT / 'platforms/windows', env={**os.environ, 'GOOS': goos, 'GOARCH': arch, 'CGO_ENABLED': '0'}, check=True)
        outputs.append(output)
    licenses = OUT / 'AI-Secretary-Support-Licenses.zip'
    with zipfile.ZipFile(licenses, 'w', zipfile.ZIP_DEFLATED) as archive:
        for file in sorted((ROOT / 'platforms/windows/third_party').rglob('*')):
            if file.is_file():
                archive.write(file, 'third_party/' + file.relative_to(ROOT / 'platforms/windows/third_party').as_posix())
    outputs.append(licenses)
    inputs = sorted((ROOT / 'platforms/windows').rglob('*.go')) + [ROOT / 'platforms/windows/go.mod', ROOT / 'platforms/windows/go.sum']
    source = hashlib.sha256()
    for file in inputs:
        source.update(file.relative_to(ROOT).as_posix().encode() + b'\0' + file.read_bytes() + b'\0')
    manifest = {p.name: hashlib.sha256(p.read_bytes()).hexdigest() for p in outputs}
    (OUT / 'SHA256SUMS').write_text(''.join(f'{value}  {name}\n' for name, value in manifest.items()))
    (OUT / 'artifact.json').write_text(json.dumps({'protocol': 1, 'version': version, 'source_tree_sha256': source.hexdigest(), 'source_commit': subprocess.check_output(['git', 'rev-parse', 'HEAD'], cwd=ROOT, text=True).strip(), 'files': manifest}, indent=2) + '\n')
    print(json.dumps({'version': version, 'directory': str(OUT)}))

def verify(build_id=None):
    artifact = json.loads((OUT / 'artifact.json').read_text())
    if build_id is not None:
        base = (ROOT / 'version').read_text().strip()
        commit = subprocess.check_output(['git', 'rev-parse', 'HEAD'], cwd=ROOT, text=True).strip()
        if artifact.get('protocol') != 1 or artifact.get('version') != f'{base}+support.{build_id}' or artifact.get('source_commit') != commit:
            raise ValueError('Support artifact source or version mismatch')
        names = {
            f'AI-Secretary-Support-{base}-{build_id}-windows-x64.exe',
            f'AI-Secretary-Diagnose-{base}-{build_id}-windows-x64.exe',
            'ai-secretary-support-relay-linux-amd64',
            'ai-secretary-diagnose-macos-arm64',
            'ai-secretary-diagnose-linux-amd64',
            'AI-Secretary-Support-Licenses.zip',
        }
        if set(artifact.get('files', {})) != names:
            raise ValueError('Support artifact file set mismatch')
    expected = ''.join(f'{value}  {name}\n' for name, value in artifact['files'].items())
    if (OUT / 'SHA256SUMS').read_text() != expected:
        raise ValueError('Checksum manifest mismatch')
    for name, value in artifact['files'].items():
        if Path(name).name != name or hashlib.sha256((OUT / name).read_bytes()).hexdigest() != value:
            raise ValueError('Support artifact mismatch')
    print('Support artifacts verified')

def prepare_public(build_id):
    if build_id is None:
        raise ValueError('Build identifier required for publication')
    verify(build_id)
    artifact = json.loads((OUT / 'artifact.json').read_text())
    base = (ROOT / 'version').read_text().strip()
    names = (f'AI-Secretary-Support-{base}-{build_id}-windows-x64.exe',
             'AI-Secretary-Support-Licenses.zip')
    if PUBLIC_OUT.exists() and any(PUBLIC_OUT.iterdir()):
        raise ValueError('Public support directory must be empty')
    PUBLIC_OUT.mkdir(parents=True, exist_ok=True)
    for name in names:
        shutil.copyfile(OUT / name, PUBLIC_OUT / name)
    (PUBLIC_OUT / 'SHA256SUMS').write_text(''.join(
        f'{artifact["files"][name]}  {name}\n' for name in names))
    print('Public client, licenses and checksums prepared')

if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--build-id')
    parser.add_argument('--verify', action='store_true')
    parser.add_argument('--prepare-public', action='store_true')
    args = parser.parse_args()
    if args.prepare_public:
        prepare_public(args.build_id)
    elif args.verify:
        verify(args.build_id)
    else:
        build(args.build_id or 'dev.' + datetime.now(timezone.utc).strftime('%Y%m%d%H%M%S'))

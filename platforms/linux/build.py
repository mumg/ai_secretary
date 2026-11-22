#!/usr/bin/env python3
"""Build self-contained Linux x86_64 AppImage, DEB and RPM packages."""
from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tarfile
import urllib.request

ROOT = Path(__file__).resolve().parents[2]
HERE = ROOT / 'platforms/linux'
OUT = ROOT / 'dist/linux'
POSTGRES_IMAGE = 'ai-secretary-postgres:17.6-ubuntu22.04'
CADDY_IMAGE = 'caddy@sha256:4c6e91c6ed0e2fa03efd5b44747b625fec79bc9cd06ac5235a779726618e530d'
NODE_URL = 'https://nodejs.org/dist/v24.14.0/node-v24.14.0-linux-x64.tar.xz'
NODE_SHA256 = '41cd79bb7877c81605a9e68ec4c91547774f46a40c67a17e34d7179ef11729df'
CADDY_LICENSE_URL = 'https://raw.githubusercontent.com/caddyserver/caddy/v2.10.2/LICENSE'
CADDY_LICENSE_SHA256 = 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30'


def run(*args, **kwargs):
    return subprocess.run([str(arg) for arg in args], check=True, **kwargs)


def digest(file: Path) -> str:
    sha = hashlib.sha256()
    with file.open('rb') as stream:
        for chunk in iter(lambda: stream.read(1024 * 1024), b''):
            sha.update(chunk)
    return sha.hexdigest()


def download(url: str, filename: str, expected: str) -> Path:
    target = OUT / 'cache' / filename
    target.parent.mkdir(parents=True, exist_ok=True)
    if target.is_file() and digest(target) == expected:
        return target
    temporary = target.with_name(target.name + '.download')
    temporary.unlink(missing_ok=True)
    try:
        with urllib.request.urlopen(url, timeout=120) as source, temporary.open('wb') as output:
            shutil.copyfileobj(source, output)
        if digest(temporary) != expected:
            raise ValueError(f'Checksum mismatch: {filename}')
        temporary.replace(target)
    finally:
        temporary.unlink(missing_ok=True)
    return target


def copy_container(image: str, source: str, destination: Path) -> None:
    container = subprocess.check_output(['docker', 'create', image], text=True).strip()
    try:
        run('docker', 'cp', f'{container}:{source}', destination)
    finally:
        run('docker', 'rm', '-f', container, stdout=subprocess.DEVNULL)


def payload(version: str) -> Path:
    OUT.mkdir(parents=True, exist_ok=True)
    target = OUT / 'payload'
    shutil.rmtree(target, ignore_errors=True)
    (target / 'bin').mkdir(parents=True)
    run('docker', 'build', '--quiet', '--pull', '-f', HERE / 'postgres.Dockerfile', '-t', POSTGRES_IMAGE, HERE)
    copy_container(POSTGRES_IMAGE, '/opt/ai-secretary/postgres', target / 'postgres')
    for name in ('postgres', 'initdb', 'psql'):
        run(target / 'postgres/bin' / name, '--version',
            env={**os.environ, 'LD_LIBRARY_PATH': str(target / 'postgres/lib')})
    run('docker', 'pull', CADDY_IMAGE)
    copy_container(CADDY_IMAGE, '/usr/bin/caddy', target / 'bin/caddy')
    (target / 'bin/caddy').chmod(0o755)
    caddy_license = download(CADDY_LICENSE_URL, 'Caddy-LICENSE', CADDY_LICENSE_SHA256)
    (target / 'third_party/caddy').mkdir(parents=True)
    shutil.copy2(caddy_license, target / 'third_party/caddy/LICENSE')

    node = download(NODE_URL, 'node-v24.14.0-linux-x64.tar.xz', NODE_SHA256)
    with tarfile.open(node, 'r:xz') as archive:
        folder = 'node-v24.14.0-linux-x64'
        with archive.extractfile(f'{folder}/bin/node') as source, (target / 'bin/node').open('wb') as output:
            shutil.copyfileobj(source, output)
        (target / 'third_party/node').mkdir(parents=True)
        with archive.extractfile(f'{folder}/LICENSE') as source, (target / 'third_party/node/LICENSE').open('wb') as output:
            shutil.copyfileobj(source, output)
    (target / 'bin/node').chmod(0o755)
    run(target / 'bin/node', '--version')

    for module, name in [('backend', 'improver'), ('document-parser', 'document-parser')]:
        run('go', 'build', '-trimpath', '-ldflags', f'-s -w -X main.version={version}',
            '-o', target / 'bin' / name, f'./cmd/{name}', cwd=ROOT / module,
            env={**os.environ, 'CGO_ENABLED': '0', 'GOOS': 'linux', 'GOARCH': 'amd64'})
        shutil.copytree(ROOT / module / 'third_party', target / 'third_party' / module)
    shutil.copytree(ROOT / 'platforms/web/public', target / 'web',
                    ignore=shutil.ignore_patterns('downloads', '.DS_Store'))
    run(sys.executable, ROOT / 'scripts/build_builtin_plugins.py', OUT / 'plugins')
    run(sys.executable, ROOT / 'scripts/build_builtin_skills.py', OUT / 'plugins')
    run(sys.executable, ROOT / 'platforms/browser-extension/build.py', '--output', OUT / 'extension.zip',
        '--backend-web', target / 'web')
    shutil.copy2(ROOT / 'platforms/macos/ca.cnf', target / 'ca.cnf')

    # Keep the CPU fallback compatible with the oldest supported desktop glibc.
    embedding_image = f'ai-secretary-desktop-embedding:{version}'
    run('docker', 'build', '--target', 'rocm', '--build-arg',
        'CPU_BUILD_IMAGE=ubuntu:22.04@sha256:5ec03bb3441e8b0bf3b4f9cd4629a1ae763010dc3035bb8da3ae6cf026486401',
        '--build-arg', f'APP_VERSION={version}', '-f', ROOT / 'platforms/docker/embedding.Dockerfile',
        '-t', embedding_image, ROOT)
    copy_container(embedding_image, '/service', target / 'embedding')

    files = {}
    for file in sorted(target.rglob('*')):
        relative = str(file.relative_to(target))
        if file.is_symlink():
            if not file.resolve().is_relative_to(target.resolve()):
                raise ValueError(f'Unsafe payload symlink: {relative}')
            files[relative] = 'symlink:' + os.readlink(file)
        elif file.is_file():
            files[relative] = digest(file)
    (target / 'files.json').write_text(json.dumps(files, indent=2, sort_keys=True) + '\n', encoding='utf8')
    (target / 'release.json').write_text(json.dumps({
        'version': version, 'digest': digest(target / 'files.json'),
    }, indent=2) + '\n', encoding='utf8')
    return target


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument('--payload-only', action='store_true')
    args = parser.parse_args()
    if sys.platform != 'linux' or os.uname().machine != 'x86_64':
        raise SystemExit('Build Linux x86_64 packages on a Linux x86_64 host.')
    version = (ROOT / 'version').read_text(encoding='utf8').strip()
    package = json.loads((ROOT / 'platforms/macos/package.json').read_text(encoding='utf8'))
    if not re.fullmatch(r'\d+\.\d+\.\d+', version) or package['version'] != version:
        raise ValueError('Desktop version differs from root version')
    payload(version)
    if not args.payload_only:
        if not (ROOT / 'platforms/macos/node_modules').is_dir():
            run('npm', 'ci', '--prefix', ROOT / 'platforms/macos', '--no-audit', '--no-fund')
        run('npm', 'exec', '--', 'electron-builder', '--config', HERE / 'electron-builder.cjs',
            '--linux', 'AppImage', 'deb', 'rpm', '--x64', '--publish', 'never', cwd=ROOT / 'platforms/macos')


if __name__ == '__main__':
    main()

"""Bind a tested Windows installer to its commit and verify it before publication."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import shutil

ROOT = Path(__file__).resolve().parents[2]


VARIANTS = {'standard': '', 'embeddinggemma-2': '-with-embeddinggemma-2'}


def metadata(directory, version, sha, variant='standard'):
    if not re.fullmatch(r'\d+\.\d+\.\d+', version) or not re.fullmatch(r'[0-9a-f]{40}', sha):
        raise ValueError('Invalid version or commit SHA')
    if variant not in VARIANTS:
        raise ValueError('Unknown Windows installer variant')
    name = f'AI-Secretary-Setup-{version}-windows-x64{VARIANTS[variant]}.exe'
    if sorted(p.name for p in directory.glob('*.exe')) != [name]:
        raise ValueError('Artifact must contain exactly the expected installer version')
    with (directory / name).open('rb') as stream:
        digest = hashlib.file_digest(stream, 'sha256').hexdigest()
    if (directory / 'SHA256SUMS').read_text().strip() != f'{digest}  {name}':
        raise ValueError('Installer checksum mismatch')
    model = json.loads((ROOT / 'embedding-service/model.json').read_text(encoding='utf-8')) if variant == 'embeddinggemma-2' else None
    return dict(schema=2, commit=sha, version=version, variant=variant, embedding_model=model,
                validation='windows-install-smoke-tested', file=name, sha256=digest)


def verify(directory, version, sha, variant='standard'):
    expected = metadata(directory, version, sha, variant)
    if json.loads((directory / 'artifact.json').read_text()) != expected:
        raise ValueError('Artifact provenance does not match commit, version or checksum')


def prepare_public(directory, output, version, sha):
    if set(p.name for p in directory.iterdir()) != set(VARIANTS):
        raise ValueError('Both tested installer variants are required')
    manifests = []
    for variant in VARIANTS:
        verify(directory / variant, version, sha, variant)
        manifests.append(metadata(directory / variant, version, sha, variant))
    if output.exists() and any(output.iterdir()):
        raise ValueError('Public artifact directory must be empty')
    output.mkdir(parents=True, exist_ok=True)
    for manifest in manifests:
        shutil.copyfile(directory / manifest['variant'] / manifest['file'], output / manifest['file'])
    (output / 'SHA256SUMS').write_text(''.join(f"{m['sha256']}  {m['file']}\n" for m in manifests), encoding='utf-8')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=['create', 'verify', 'prepare-public'])
    parser.add_argument('--sha', required=True)
    parser.add_argument('--variant', choices=list(VARIANTS), default='standard')
    parser.add_argument('--directory', type=Path)
    args = parser.parse_args()
    directory = args.directory or ROOT / 'dist/windows'
    version = (ROOT / 'version').read_text().strip()
    if args.action == 'prepare-public':
        prepare_public(directory / 'artifacts', directory / 'public', version, args.sha)
    elif args.action == 'create':
        (directory / 'artifact.json').write_text(json.dumps(metadata(directory, version, args.sha, args.variant), indent=2) + '\n')
    else:
        verify(directory, version, args.sha, args.variant)
    print(f'Artifact {args.action}: {version}, {args.sha}')

"""Package only the curated portable skill resources shipped in desktop releases."""
import argparse
import hashlib
import json
from pathlib import Path
import zipfile

ROOT = Path(__file__).resolve().parents[1]


def build(destination: Path) -> None:
    destination.mkdir(parents=True, exist_ok=True)
    metadata = []
    replacements = json.loads((ROOT / 'scripts/builtin_skill_replacements.json').read_text())
    for name in ['mts-presentation', 'merge-request-review', 'mts-arch-c4', 'mts-arch-adr', 'mts-arch-ops', 'skill-creator']:
        source = ROOT / 'skills' / name
        if not (source / 'SKILL.md').is_file():
            raise ValueError(f'Missing bundled skill instructions: {name}')
        files = sorted(p for p in source.rglob('*')
                       if p.is_file() and not any(part.startswith('.') for part in p.relative_to(source).parts))
        if len(files) > 128 or any(p.is_symlink() or p.stat().st_size > 16 << 20 for p in files):
            raise ValueError('Invalid bundled skill resources')
        if sum(p.stat().st_size for p in files) > 32 << 20:
            raise ValueError('Bundled skill exceeds resource budget')
        package = destination / f'{name}.zip'
        with zipfile.ZipFile(package, 'w', zipfile.ZIP_DEFLATED) as archive:
            for file in files:
                info = zipfile.ZipInfo(file.relative_to(source).as_posix(), date_time=(2026, 1, 1, 0, 0, 0))
                info.compress_type = zipfile.ZIP_DEFLATED
                info.external_attr = 0o100600 << 16
                archive.writestr(info, file.read_bytes())
        raw = package.read_bytes()
        if len(raw) > 32 << 20:
            raise ValueError('Bundled skill exceeds package budget')
        metadata.append({'id': name, 'file': package.name,
                         'sha256': hashlib.sha256(raw).hexdigest(),
                         'replaces': replacements.get(name, [])})
    (destination / 'skills.json').write_text(json.dumps(metadata, indent=2) + '\n', encoding='utf-8')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('destination', type=Path)
    build(parser.parse_args().destination)

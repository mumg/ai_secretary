"""Package only the curated portable skill resources shipped in the macOS DMG."""
import argparse
import hashlib
import json
from pathlib import Path
import zipfile

ROOT = Path(__file__).resolve().parents[1]


def build(destination: Path) -> None:
    source = ROOT / 'skills/mts-presentation'
    files = [source / 'SKILL.md', source / 'secretary.json']
    for directory in ['assets', 'references']:
        files += sorted(p for p in (source / directory).rglob('*')
                        if p.is_file() and not p.name.startswith('.'))
    if len(files) > 128 or any(p.is_symlink() or p.stat().st_size > 16 << 20 for p in files):
        raise ValueError('Invalid bundled skill resources')
    if sum(p.stat().st_size for p in files) > 32 << 20:
        raise ValueError('Bundled skill exceeds resource budget')
    destination.mkdir(parents=True, exist_ok=True)
    package = destination / 'mts-presentation.zip'
    with zipfile.ZipFile(package, 'w', zipfile.ZIP_DEFLATED) as archive:
        for file in files:
            info = zipfile.ZipInfo(file.relative_to(source).as_posix(), date_time=(2026, 1, 1, 0, 0, 0))
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = 0o100600 << 16
            archive.writestr(info, file.read_bytes())
    raw = package.read_bytes()
    if len(raw) > 32 << 20:
        raise ValueError('Bundled skill exceeds package budget')
    (destination / 'skills.json').write_text(json.dumps([{
        'id': 'mts-presentation', 'file': package.name,
        'sha256': hashlib.sha256(raw).hexdigest(),
        'replaces': json.loads((ROOT / 'scripts/builtin_skill_replacements.json').read_text())['mts-presentation'],
    }], indent=2) + '\n', encoding='utf-8')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('destination', type=Path)
    build(parser.parse_args().destination)

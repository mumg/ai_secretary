#!/usr/bin/env python3
"""Export platform icons from approved artwork (ImageMagick, macOS iconutil).

This design-time export is not a dependency of application builds.
"""
from __future__ import annotations

import argparse
import base64
from pathlib import Path
import shutil
import struct
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
MASTER = ROOT / 'assets/secretary-icon.png'
BACKGROUND = '#1D2023'


def png(destination: Path, size: int, *, opaque: bool = False) -> None:
    destination.parent.mkdir(parents=True, exist_ok=True)
    args = ['magick', str(MASTER), '-resize', f'{size}x{size}', '-strip']
    if opaque:
        args += ['-background', BACKGROUND, '-alpha', 'remove', '-alpha', 'off']
    encoding = 'PNG24' if opaque else 'PNG32'
    subprocess.run([*args, f'{encoding}:{destination}'], check=True)


def generate(ios_root: Path | None = None) -> None:
    if not shutil.which('magick'):
        raise SystemExit('Install ImageMagick to export icons; builds use checked-in assets.')
    if MASTER.read_bytes()[:8] != b'\x89PNG\r\n\x1a\n':
        raise ValueError('The canonical application icon must be a PNG')
    with tempfile.TemporaryDirectory(prefix='secretary-icons-') as directory:
        temporary = Path(directory)
        web = temporary / 'web.png'
        png(web, 512)
        # Self-contained SVG preserves existing favicon and illustration URLs.
        encoded = base64.b64encode(web.read_bytes()).decode('ascii')
        svg = ('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512" '
               'role="img" aria-labelledby="title desc">\n'
               '  <title id="title">AI Секретарь</title>\n'
               '  <desc id="desc">Секретарь в гарнитуре, красные акценты на графитовом фоне.</desc>\n'
               f'  <image width="512" height="512" href="data:image/png;base64,{encoded}"/>\n'
               '</svg>\n')
        for name in ['assets/secretary-robot.svg', 'platforms/web/public/assets/secretary-robot.svg']:
            (ROOT / name).write_text(svg, encoding='utf-8')

        for size in [16, 32, 48, 128]:
            png(ROOT / f'platforms/browser-extension/src/icon{size}.png', size)
        png(ROOT / 'platforms/linux/assets/512x512.png', 512)
        png(ROOT / 'platforms/android/app/src/main/res/drawable-nodpi/secretary_icon.png', 512)

        # PNG entries retain a real 256px image for electron-builder.
        images = []
        for size in [16, 24, 32, 48, 64, 128, 256]:
            file = temporary / f'windows-{size}.png'
            png(file, size)
            images.append((size, file.read_bytes()))
        offset = 6 + 16 * len(images)
        entries = []
        for size, data in images:
            entries.append(struct.pack('<BBBBHHII', size % 256, size % 256,
                                       0, 0, 1, 32, len(data), offset))
            offset += len(data)
        ico = struct.pack('<HHH', 0, 1, len(images)) + b''.join(entries)
        ico += b''.join(data for _, data in images)
        (ROOT / 'platforms/windows/assets/secretary.ico').write_bytes(ico)

        if shutil.which('iconutil'):
            iconset = temporary / 'secretary.iconset'
            iconset.mkdir()
            for size in [16, 32, 128, 256, 512]:
                for scale in [1, 2]:
                    suffix = '@2x' if scale == 2 else ''
                    png(iconset / f'icon_{size}x{size}{suffix}.png', size * scale)
            subprocess.run(['iconutil', '-c', 'icns', str(iconset), '-o',
                            str(ROOT / 'platforms/macos/assets/secretary.icns')], check=True)
        else:
            print('ICNS export skipped: run this script on macOS to update it.')

        if ios_root is not None:
            assets = ios_root / 'Secretary/Assets.xcassets'
            if not assets.is_dir():
                raise ValueError('iOS asset catalog not found')
            # App Store icons must be opaque; launch illustrations retain corners.
            png(assets / 'AppIcon.appiconset/Icon.png', 1024, opaque=True)
            png(assets / 'LaunchIcon.imageset/Icon.png', 1024)
    print('Application icons exported from assets/secretary-icon.png')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--ios-root', type=Path, help='Optional separate iOS checkout')
    generate(parser.parse_args().ios_root)

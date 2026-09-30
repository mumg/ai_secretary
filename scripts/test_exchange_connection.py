#!/usr/bin/env python3
"""Interactive, privacy-safe EWS/NTLM connectivity diagnostic for macOS.

Run from the repository root: python3 scripts/test_exchange_connection.py
Send only the printed result; the password is never passed on the command line.
"""

import getpass
import json
from pathlib import Path
import subprocess
import sys
from urllib.parse import urlparse


ROOT = Path(__file__).resolve().parents[1]
CONFIG = Path('/Applications/secretary-config.json')


def configured_ews_url() -> str:
    try:
        config = json.loads(CONFIG.read_text())
        for source in config.get('sources', []):
            if source.get('source_type') == 'exchange':
                return source.get('settings', {}).get('ews_url', '')
    except (FileNotFoundError, ValueError):
        pass
    return ''


def main() -> int:
    if not sys.stdin.isatty():
        print('Run this script in an interactive terminal.', file=sys.stderr)
        return 2
    default_url = configured_ews_url()
    url = input(f'EWS URL [{default_url}]: ').strip() or default_url
    parsed = urlparse(url)
    if parsed.scheme != 'https' or not parsed.hostname or parsed.username or parsed.password:
        print('Enter an HTTPS URL without credentials.', file=sys.stderr)
        return 2
    username = input('Exchange username: ').strip()
    password = getpass.getpass('Exchange password (hidden): ')
    if not username or not password:
        print('Username and password are required.', file=sys.stderr)
        return 2
    print(f'Testing {parsed.hostname}; no message will be sent or modified.', flush=True)
    result = subprocess.run(
        ['go', 'run', './cmd/exchange-diagnostic'],
        input=json.dumps({'url': url, 'username': username, 'password': password}),
        text=True, capture_output=True, cwd=ROOT / 'backend', timeout=90, check=False,
    )
    password = ''
    if result.stdout:
        print(result.stdout, end='')
    if result.returncode:
        print('Diagnostic failed to run:', result.stderr.strip(), file=sys.stderr)
    return result.returncode


if __name__ == '__main__':
    raise SystemExit(main())

#!/usr/bin/env python3
"""Interactive EWS authentication and inbox-list diagnostic for macOS.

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


def configured_exchange() -> tuple[str, str]:
    try:
        config = json.loads(CONFIG.read_text())
        for source in config.get('sources', []):
            if source.get('source_type') == 'exchange':
                settings = source.get('settings', {})
                return settings.get('ews_url', ''), settings.get('auth_type', 'ntlm')
    except (FileNotFoundError, ValueError):
        pass
    return 'https://e-mail.mts.ru/EWS/Exchange.asmx', 'ntlm'


def main() -> int:
    if not sys.stdin.isatty():
        print('Run this script in an interactive terminal.', file=sys.stderr)
        return 2
    default_url, default_auth = configured_exchange()
    url = input(f'EWS URL [{default_url}]: ').strip() or default_url
    parsed = urlparse(url)
    if parsed.scheme != 'https' or not parsed.hostname or parsed.username or parsed.password:
        print('Enter an HTTPS URL without credentials.', file=sys.stderr)
        return 2
    if default_auth not in {'ntlm', 'basic', 'digest', 'noauth'}:
        default_auth = 'ntlm'
    auth_type = input(f'Auth type (ntlm/basic/digest/noauth) [{default_auth}]: ').strip().lower() or default_auth
    if auth_type not in {'ntlm', 'basic', 'digest', 'noauth'}:
        print('Choose ntlm, basic, digest or noauth.', file=sys.stderr)
        return 2
    username = input('Exchange username: ').strip()
    password = getpass.getpass('Exchange password (hidden): ') if auth_type != 'noauth' else ''
    if auth_type != 'noauth' and (not username or not password):
        print('Username and password are required.', file=sys.stderr)
        return 2
    print(f'Testing {parsed.hostname}; the inbox is read without changing messages.', flush=True)
    result = subprocess.run(
        ['go', 'run', './cmd/exchange-diagnostic'],
        input=json.dumps({'url': url, 'username': username, 'password': password, 'auth_type': auth_type}),
        text=True, capture_output=True, cwd=ROOT / 'backend', timeout=190, check=False,
    )
    password = ''
    if result.stdout:
        print(result.stdout, end='')
    if result.returncode:
        print('Diagnostic failed to run:', result.stderr.strip(), file=sys.stderr)
    return result.returncode


if __name__ == '__main__':
    raise SystemExit(main())

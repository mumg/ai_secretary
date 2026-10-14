"""Fetch the reviewed offline GGUF model while building an installation artifact."""
import hashlib
import json
from pathlib import Path
import shutil
import sys
import urllib.request


def download(destination, manifest=None):
    meta = json.loads(Path(manifest or Path(__file__).with_name('model.json')).read_text())
    target = Path(destination)
    target.parent.mkdir(parents=True, exist_ok=True)
    temporary = target.with_suffix('.partial')
    url = f"https://huggingface.co/{meta['repo']}/resolve/{meta['revision']}/{meta['filename']}"
    try:
        with urllib.request.urlopen(url, timeout=120) as response, temporary.open('wb') as output:
            shutil.copyfileobj(response, output)
        with temporary.open('rb') as stream:
            digest = hashlib.file_digest(stream, 'sha256').hexdigest()
        if temporary.stat().st_size != meta['bytes'] or digest != meta['sha256']:
            raise ValueError('Embedding model size or checksum mismatch')
        temporary.replace(target)
    finally:
        temporary.unlink(missing_ok=True)


if __name__ == '__main__':
    download(sys.argv[1])

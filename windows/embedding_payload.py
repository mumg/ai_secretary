"""Bundle the shared offline model and checksum-pinned Windows CPU engine."""
import json
from pathlib import Path
import shutil
import tarfile
import zipfile


def bundle(root, out, payload, vendors, download):
    destination = payload / 'embedding'
    engine = destination / 'engine'
    engine.mkdir(parents=True)
    with zipfile.ZipFile(vendors['embedding_engine']) as archive:
        for entry in archive.infolist():
            if entry.is_dir():
                continue
            name = Path(entry.filename).name
            if entry.filename != name:
                raise ValueError('Unexpected embedding engine archive layout')
            if name.lower().endswith('.dll') or name == 'llama-server.exe' or name.startswith('LICENSE'):
                with archive.open(entry) as source, (engine / name).open('wb') as target:
                    shutil.copyfileobj(source, target)
    if not (engine / 'llama-server.exe').exists():
        raise ValueError('Windows embedding engine missing')
    source = download({'filename': 'llama-b11609-source.tar.gz',
        'url': 'https://github.com/ggml-org/llama.cpp/archive/refs/tags/b11609.tar.gz',
        'sha256': 'd07ca001968d167743b97841298845bdabf86cc5a4e555f39e522e57b7ea0207'}, out / 'vendor')
    with tarfile.open(source) as archive:
        (engine / 'LICENSE').write_bytes(archive.extractfile('llama.cpp-b11609/LICENSE').read())
    for name in ['desktop.cjs', 'llama-runtime.cjs', 'model.json', 'MODEL-LICENSE', 'MODEL-NOTICE']:
        shutil.copy2(root / 'embedding-service' / name, destination / name)
    meta = json.loads((destination / 'model.json').read_text())
    model = download({'filename': meta['filename'], 'sha256': meta['sha256'],
        'url': f"https://huggingface.co/{meta['repo']}/resolve/{meta['revision']}/{meta['filename']}"}, out / 'vendor')
    if model.stat().st_size != meta['bytes']:
        raise ValueError('Embedding model size mismatch')
    shutil.copy2(model, destination / 'model.gguf')

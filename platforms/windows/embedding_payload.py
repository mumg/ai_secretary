"""Bundle the shared Windows CPU engine and model catalogs without weights."""
import json
import hashlib
from pathlib import Path
import shutil
import tarfile
import zipfile


def bundle(root, out, payload, vendors, download, include_model=False):
    destination = payload / 'embedding'
    engine = destination / 'engine'
    engine.mkdir(parents=True)
    def extract(file, target):
        target.mkdir(parents=True, exist_ok=True)
        with zipfile.ZipFile(file) as archive:
            for entry in archive.infolist():
                if entry.is_dir():
                    continue
                name = Path(entry.filename).name
                if entry.filename != name:
                    raise ValueError('Unexpected model engine archive layout')
                if name.lower().endswith('.dll') or name == 'llama-server.exe' or name.startswith('LICENSE'):
                    with archive.open(entry) as source, (target / name).open('wb') as output:
                        shutil.copyfileobj(source, output)
    extract(vendors['embedding_engine'], engine)
    extract(vendors['embedding_cuda'], engine / 'cuda')
    extract(vendors['embedding_cuda_runtime'], engine / 'cuda')
    extract(vendors['embedding_rocm'], engine / 'rocm')
    if not (engine / 'rocm/ggml-hip.dll').is_file():
        raise ValueError('Windows ROCm backend missing')
    extract(vendors['embedding_vulkan'], engine / 'vulkan')
    for directory in [engine, engine / 'cuda', engine / 'rocm', engine / 'vulkan']:
        if not (directory / 'llama-server.exe').exists():
            raise ValueError('Windows model engine missing')
    (engine / 'engines.json').write_text(json.dumps([
        {'backend': 'cuda', 'binary': 'cuda/llama-server.exe'},
        {'backend': 'rocm', 'binary': 'rocm/llama-server.exe'},
        {'backend': 'vulkan', 'binary': 'vulkan/llama-server.exe'},
        {'backend': 'cpu', 'binary': 'llama-server.exe'},
    ]))
    source = download({'filename': 'llama-b11609-source.tar.gz',
        'url': 'https://github.com/ggml-org/llama.cpp/archive/refs/tags/b11609.tar.gz',
        'sha256': 'd07ca001968d167743b97841298845bdabf86cc5a4e555f39e522e57b7ea0207'}, out / 'vendor')
    with tarfile.open(source) as archive:
        (engine / 'LICENSE').write_bytes(archive.extractfile('llama.cpp-b11609/LICENSE').read())
    for name in ['desktop.cjs', 'ryzen-ai.cjs', 'llama-runtime.cjs', 'local-maintenance.cjs', 'llama-log.cjs', 'local-models.cjs', 'llm-models.json', 'embedding-models.json', 'model.json', 'MODEL-LICENSE', 'MODEL-NOTICE']:
        shutil.copy2(root / 'embedding-service' / name, destination / name)
    npu = destination / 'fastflowlm'
    npu.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(vendors['fastflowlm']) as archive:
        for entry in archive.infolist():
            target = npu / entry.filename
            if not target.resolve().is_relative_to(npu.resolve()):
                raise ValueError('Unsafe NPU runtime archive path')
            if not entry.is_dir():
                target.parent.mkdir(parents=True, exist_ok=True)
                with archive.open(entry) as source, target.open('wb') as output:
                    shutil.copyfileobj(source, output)
    for name in ['flm.exe', 'model_list.json', 'LICENSE_BINARY.txt', 'LICENSE_RUNTIME.txt', 'THIRD_PARTY_NOTICES.txt']:
        if not (npu / name).is_file():
            raise ValueError('Incomplete NPU runtime')
    if include_model:
        bundle_model(destination, out / 'vendor', download)


def bundle_model(destination, cache, download):
    model = json.loads((destination / 'model.json').read_text(encoding='utf-8'))
    source = download({**model, 'url': f"https://huggingface.co/{model['repo']}/resolve/{model['revision']}/{model['filename']}"}, cache)
    target = destination / 'model.gguf'
    shutil.copy2(source, target)
    with target.open('rb') as stream:
        digest = hashlib.file_digest(stream, 'sha256').hexdigest()
    if target.stat().st_size != model['bytes'] or digest != model['sha256']:
        target.unlink()
        raise ValueError('Bundled embedding model size or checksum mismatch')

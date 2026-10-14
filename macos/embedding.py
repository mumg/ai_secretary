"""Package a pinned universal Metal/CPU model engine and an offline GGUF model."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import tarfile


def bundle(root, out, payload, download):
    source = download({
        'filename': 'llama-b11609-source.tar.gz',
        'url': 'https://github.com/ggml-org/llama.cpp/archive/refs/tags/b11609.tar.gz',
        'sha256': 'd07ca001968d167743b97841298845bdabf86cc5a4e555f39e522e57b7ea0207',
    })
    cmake = os.environ.get('CMAKE', 'cmake')
    build_root = out / 'embedding-build'
    build_root.mkdir(parents=True, exist_ok=True)
    with tarfile.open(source) as archive:
        archive.extractall(build_root, filter='data')
    src = (build_root / 'llama.cpp-b11609').resolve()
    destination = payload / 'embedding'
    (destination / 'engine').mkdir(parents=True)
    variants = []
    for backend in ['metal', 'cpu']:
        binaries = []
        for arch in ['arm64', 'x86_64']:
            target = (build_root / (arch if backend == 'cpu' else f'{backend}-{arch}')).resolve()
            shutil.rmtree(target / 'tools/ui/dist', ignore_errors=True)
            subprocess.run([cmake, '-S', str(src), '-B', str(target),
                '-DCMAKE_BUILD_TYPE=Release', f'-DCMAKE_OSX_ARCHITECTURES={arch}',
                '-DCMAKE_OSX_DEPLOYMENT_TARGET=13.0', '-DBUILD_SHARED_LIBS=OFF',
                '-DGGML_NATIVE=OFF', f"-DGGML_METAL={'ON' if backend == 'metal' else 'OFF'}",
                '-DGGML_METAL_EMBED_LIBRARY=ON', '-DGGML_BLAS=OFF',
                '-DGGML_OPENMP=OFF', '-DGGML_RPC=OFF', '-DLLAMA_OPENSSL=OFF',
                '-DLLAMA_CURL=OFF', '-DLLAMA_BUILD_TESTS=OFF', '-DLLAMA_BUILD_EXAMPLES=OFF',
                '-DLLAMA_BUILD_SERVER=ON', '-DLLAMA_BUILD_UI=OFF', '-DLLAMA_USE_PREBUILT_UI=OFF',
                '-DLLAMA_UI_GZIP=OFF'], check=True)
            subprocess.run([cmake, '--build', str(target), '--target', 'llama-server', '-j', '4'], check=True)
            binaries.append(target / 'bin/llama-server')
        name = 'metal/llama-server' if backend == 'metal' else 'llama-server'
        binary = destination / 'engine' / name
        binary.parent.mkdir(parents=True, exist_ok=True)
        subprocess.run(['lipo', '-create', *map(str, binaries), '-output', str(binary)], check=True)
        variants.append({'backend': backend, 'binary': name})
    (destination / 'engine/engines.json').write_text(json.dumps(variants))
    for name in ['desktop.cjs', 'llama-runtime.cjs', 'local-models.cjs', 'llm-models.json', 'model.json', 'MODEL-LICENSE', 'MODEL-NOTICE']:
        shutil.copy2(root / 'embedding-service' / name, destination / name)
    shutil.copy2(src / 'LICENSE', destination / 'engine/LICENSE')
    for notice in (src / 'vendor').rglob('LICENSE*'):
        if notice.is_file():
            target = destination / 'engine/licenses' / notice.relative_to(src / 'vendor')
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(notice, target)
    model = json.loads((destination / 'model.json').read_text())
    file = download({'filename': model['filename'], 'sha256': model['sha256'],
        'url': f"https://huggingface.co/{model['repo']}/resolve/{model['revision']}/{model['filename']}"})
    shutil.copy2(file, destination / 'model.gguf')

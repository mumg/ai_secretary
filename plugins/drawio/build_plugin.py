"""Build a pinned offline editor package. Upstream assets remain plugin-owned."""
from __future__ import annotations
import argparse
import hashlib
import io
import json
from pathlib import Path
import urllib.request
import zipfile

HERE=Path(__file__).resolve().parent
ROOT=HERE.parents[1]

def archive(files: dict[str,bytes]) -> bytes:
    out=io.BytesIO()
    with zipfile.ZipFile(out,'w') as z:
        for name,data in sorted(files.items()):
            item=zipfile.ZipInfo(name,(2026,1,1,0,0,0));item.compress_type=zipfile.ZIP_DEFLATED;item.external_attr=0o100600<<16
            z.writestr(item,data)
    return out.getvalue()

def build(output: Path):
    upstream=json.loads((HERE/'upstream.json').read_text())
    cache=ROOT/'dist/drawio'/('draw-'+upstream['version']+'.war');cache.parent.mkdir(parents=True,exist_ok=True)
    if not cache.exists() or hashlib.sha256(cache.read_bytes()).hexdigest()!=upstream['sha256']:
        with urllib.request.urlopen(upstream['url'],timeout=120) as response:
            raw=response.read(64<<20)
        if hashlib.sha256(raw).hexdigest()!=upstream['sha256']:raise ValueError('Upstream checksum mismatch')
        cache.write_bytes(raw)
    resources={}
    with zipfile.ZipFile(cache) as z:
        for f in z.infolist():
            name=f.filename
            if f.is_dir() or not (name.startswith(('images/','img/','js/','resources/','shapes/','stencils/','styles/','mxgraph/','math4/','templates/')) or name in {'index.html','favicon.ico'}):continue
            if name.startswith(('js/integrate','js/viewer')) or name.endswith('.map'):continue
            if '..' in Path(name).parts or name.startswith('/') or '\\' in name:raise ValueError('Invalid upstream path')
            resources['drawio/'+name]=z.read(f)
    index=resources['drawio/index.html'].decode()
    index=index.replace('<script src="js/main.js"></script>','<script src="../editor-hook.js"></script><script src="js/main.js"></script>')
    resources['drawio/index.html']=index.encode()
    for name in ['editor.html','editor.css','editor-hook.js']:
        resources[name]=(HERE/name).read_bytes()
    resources['editor.js']=(HERE/'dist/editor.js').read_bytes()
    resources['layout-worker.js']=(HERE/'dist/layout-worker.js').read_bytes()
    resources['assets/Arimo.ttf']=(HERE/'assets/Arimo.ttf').read_bytes()
    resources['assets/LICENSE.txt']=(HERE/'assets/LICENSE.txt').read_bytes()
    resources['drawio/LICENSE.txt']=(HERE/'assets/drawio-LICENSE.txt').read_bytes()
    resources['drawio/styles/grapheditor.css']+=b'\n@font-face{font-family:Arial;src:url(../../assets/Arimo.ttf)}\n@font-face{font-family:Helvetica;src:url(../../assets/Arimo.ttf)}\n'
    if len(resources)>4096 or sum(map(len,resources.values()))>96<<20:raise ValueError('Editor resources exceed host limits')
    files={'dist/editor.zip':archive(resources),'dist/plugin.cjs':(HERE/'dist/plugin.cjs').read_bytes(),'tools.json':(HERE/'tools.json').read_bytes(),'THIRD_PARTY_NOTICES.txt':(HERE/'dist/THIRD_PARTY_NOTICES.txt').read_bytes(),'drawio-LICENSE.txt':(HERE/'assets/drawio-LICENSE.txt').read_bytes(),'layout-ORIGIN.md':(HERE/'layout/ORIGIN.md').read_bytes()}
    files['document-ORIGIN.md']=(HERE/'document/ORIGIN.md').read_bytes()
    files['layout-upstream.json']=(HERE/'layout/upstream.json').read_bytes()
    files['assets/icon.png']=resources['drawio/images/drawlogo256.png']
    manifest={'id':'drawio','label':'draw.io','version':json.loads((HERE/'package.json').read_text())['version'],'kind':'tools','source_mode':'on_demand','file_transport':'binary','workspace_files':True,'api_version':'0.1.0','runtime':'nodejs','entrypoint':'dist/plugin.cjs','icon':'assets/icon.png','permissions':['workflow.execute'],'tools':json.loads(files['tools.json']),
        'file_readers':[{'tool_id':'inspect_drawio','extensions':['.drawio'],'mime_types':['application/vnd.jgraph.mxfile'],'max_file_bytes':2<<20}],
        'editors':[{'id':'diagram','name':'draw.io','extensions':['.drawio'],'media_type':'application/vnd.jgraph.mxfile','assets':'dist/editor.zip','entrypoint':'editor.html','operations':['validate','create','edit','layout','inspect','preview','export']}],
        'sha256':{name:hashlib.sha256(data).hexdigest() for name,data in files.items()}}
    files['manifest.json']=json.dumps(manifest,ensure_ascii=False,separators=(',',':')).encode()
    raw=archive(files)
    if len(raw)>32<<20 or len(files['manifest.json'])>65536:raise ValueError('Plugin package exceeds host limits')
    output.parent.mkdir(parents=True,exist_ok=True);output.write_bytes(raw)
    print(f'Built {output.name}: {len(raw)} bytes, {len(resources)} local editor assets')

if __name__=='__main__':
    parser=argparse.ArgumentParser(description=__doc__);parser.add_argument('--output',type=Path,default=ROOT/'dist/drawio.secretary-plugin');build(parser.parse_args().output)

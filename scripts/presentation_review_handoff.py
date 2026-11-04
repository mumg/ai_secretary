"""Inspect the next public Codex evaluation request; never reads private turns."""
from pathlib import Path
import argparse
import json

def main():
    parser=argparse.ArgumentParser();parser.add_argument('root');parser.add_argument('--full',action='store_true');args=parser.parse_args()
    for ready in sorted((Path(args.root)/'evaluators').glob('*/*/ready')):
        directory=ready.parent
        if (directory/'response.json').exists():continue
        request=json.loads((directory/'request.json').read_text())
        value=request['input']
        if args.full:result=request
        else:
            result={key:value[key] for key in ['mode','goal','rubric','source','question','slide','image_slides','file_text','visual_reviews'] if key in value}
            result['opened_file_available']=bool(value.get('opened_file'))
            result['last_turns']=value.get('history',[])[-2:]
            if not request['images']:result['file']=value.get('file')
        print(json.dumps({'directory':str(directory.resolve()),'role':request['role'],'images':request['images'],'request':result},ensure_ascii=False,indent=2));break

if __name__=='__main__':main()

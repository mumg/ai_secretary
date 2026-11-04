"""Independent presentation-plan oracle and real PPTX renderer (opt-in QA)."""
from pathlib import Path
import argparse
import hashlib
import json
import os
import re
import shutil
import subprocess
import tempfile
import xml.etree.ElementTree as ET
import zipfile

ROOT = Path(__file__).resolve().parents[1]
NS = {'a':'http://schemas.openxmlformats.org/drawingml/2006/main', 'p':'http://schemas.openxmlformats.org/presentationml/2006/main'}

def normalize(text):
    text = text.lower().replace('\u00a0', ' ').replace(',', '.')
    return re.sub(r'(?<=\d)[ \u202f]+(?=\d{3}(?:\D|$))', '', text)

def contains_number(text, number):
    value = re.escape(normalize(number))
    return bool(re.search(r'(?<![\d.])'+value+r'(?!\d)(?!\.\d)', normalize(text)))

def extract(file):
    from pptx import Presentation
    deck = Presentation(file)
    slides=[]
    with zipfile.ZipFile(file) as archive:
        colors=set()
        for name in archive.namelist():
            if re.match(r'ppt/(slides/slide\d+|charts/chart\d+)\.xml$', name):
                colors.update(n.attrib['val'].upper() for n in ET.fromstring(archive.read(name)).findall('.//a:srgbClr',NS))
        for i,slide in enumerate(deck.slides):
            text=[];tables=[];charts=[];fonts=[];images=0
            for shape in slide.shapes:
                if shape.has_text_frame:
                    text.append(shape.text)
                    for paragraph in shape.text_frame.paragraphs:
                        for run in paragraph.runs:
                            fonts.append({'name':run.font.name,'size':round(run.font.size.pt,2) if run.font.size else None,'text':run.text})
                if shape.has_table:
                    rows=[[cell.text for cell in row.cells] for row in shape.table.rows];tables.append(rows);text.extend(' | '.join(row) for row in rows)
                    for row in shape.table.rows:
                        for cell in row.cells:
                            for paragraph in cell.text_frame.paragraphs:
                                for run in paragraph.runs: fonts.append({'name':run.font.name,'size':run.font.size.pt if run.font.size else None,'text':run.text})
                if shape.has_chart:
                    chart=shape.chart
                    charts.append({'type':str(chart.chart_type),'series':[{'name':s.name,'values':list(s.values)} for s in chart.series]})
                if shape.shape_type==13: images+=1
            notes=slide.notes_slide.notes_text_frame.text if slide.has_notes_slide else ''
            slides.append({'position':i+1,'text':'\n'.join(text),'notes':notes,'tables':tables,'charts':charts,'fonts':fonts,'images':images})
    return {'width':deck.slide_width,'height':deck.slide_height,'slides':slides,'colors':sorted(colors),'bytes':Path(file).stat().st_size,'sha256':hashlib.sha256(Path(file).read_bytes()).hexdigest()}

def render(file, directory):
    import pymupdf
    directory=Path(directory).resolve();directory.mkdir(parents=True,exist_ok=True)
    renderer=os.environ.get('PRESENTATION_SOFFICE',str(ROOT/'dist/presentation-tools/LibreOffice.app/Contents/MacOS/soffice'))
    # The isolated QA LibreOffice bundle discovers its bundled fonts reliably;
    # copying to ~/Library/Fonts did not make them visible in headless exports.
    # Never change the user's font installation or another LibreOffice bundle.
    # External renderers must have the required fonts installed by their owner.
    installed=[]
    with tempfile.TemporaryDirectory(prefix='secretary-pptx-render-') as profile:
        try:
            renderer_path=Path(renderer).resolve()
            qa_bundle=(ROOT/'dist/presentation-tools/LibreOffice.app').resolve()
            if renderer_path.is_relative_to(qa_bundle):
                fontdir=qa_bundle/'Contents/Resources/fonts/truetype'
                if not fontdir.is_dir():raise RuntimeError('QA LibreOffice font directory is missing')
                for source in (ROOT/'skills/mts-presentation/assets/fonts').glob('MTSSans-*.ttf'):
                    target=fontdir/(Path(profile).name+'-'+source.name)
                    shutil.copyfile(source,target);installed.append(target)
            result=subprocess.run([renderer,'--headless','-env:UserInstallation='+Path(profile).as_uri(),'--convert-to','pdf','--outdir',str(directory),str(Path(file).resolve())],capture_output=True,text=True,timeout=180)
            pdf=directory/(Path(file).stem+'.pdf')
            if result.returncode or not pdf.exists():raise RuntimeError('PPTX renderer failed: '+result.stdout+result.stderr)
            document=pymupdf.open(pdf)
            for i,page in enumerate(document):page.get_pixmap(matrix=pymupdf.Matrix(1.5,1.5)).save(directory/f'{i+1:02}.png')
        finally:
            for font in installed:font.unlink(missing_ok=True)

def verify_pptx(data, expected, context, logical_ids):
    failures=[]
    def need(ok, message):
        if not ok:failures.append(message)
    slides=data['slides'];spec=context['value']['slides'];byid={s['id']:i for i,s in enumerate(spec)}
    need((data['width'],data['height'])==(12192000,6858000),'PPTX is not 16:9')
    need(len(slides)==len(spec),'PPTX slide count differs from current context')
    need(not set(data['colors'])-set(expected['palette']),'Colors outside the brand palette: '+str(set(data['colors'])-set(expected['palette'])))
    seen=set()
    for page,layout in zip(slides,spec):
        text=page['text'];total=text+'\n'+page['notes']
        need(normalize(text) not in seen,'Duplicate slide text');seen.add(normalize(text))
        need(not re.search(r'\{[^{}\n]{1,120}\}',total),'Unresolved template placeholder')
        need(all(f['name'] in (None,'MTS Sans') for f in page['fonts']),'Unexpected font family')
        need(all(f['size'] is None or f['size']>=18 or re.fullmatch(r'\d{1,3}',f['text'].strip()) for f in page['fonts']),'Body text smaller than 18pt')
        # Context is the final approved ordering; compare text blocks individually.
        for block in layout.get('blocks',[]):
            if block.get('type')=='text' and block.get('text'):
                wanted=re.sub(r'\s+',' ',normalize(block['text'])).strip()
                got=re.sub(r'\s+',' ',normalize(text))
                need(wanted in got,'PPTX lost approved text on slide '+str(page['position']))
    for original in expected['slides']:
        sid=logical_ids.get(str(original['number']))
        if sid not in byid:
            failures.append('Missing original topic '+str(original['number']));continue
        page=slides[byid[sid]];text=page['text']+'\n'+page['notes']
        if original['number']==8 and logical_ids.get('8_extra') in byid:
            extra=slides[byid[logical_ids['8_extra']]];text+='\n'+extra['text']+'\n'+extra['notes']
        for number in original['numbers']:need(contains_number(text,number),f'Topic {original["number"]}: missing numeric fact {number}')
        points=[line.strip('-* ') for line in original['source'].splitlines() if line.startswith('- ') or re.match(r'^\d+\. ',line)]
        matched=0
        for point in points:
            words=re.findall(r'[a-zа-яё][a-zа-яё0-9-]{3,}',normalize(point))
            # Compare word stems to allow ordinary Russian inflection/shortening.
            hits=sum(w[:5] in normalize(text) for w in words)
            if not words or hits/max(len(words),1)>=.6:matched+=1
        if points:need(matched/len(points)>=.9,f'Topic {original["number"]}: mandatory points {matched}/{len(points)}')
        if original['number'] in (4,7):need(any(len(table)==7 for table in page['tables']),f'Topic {original["number"]}: missing native table with six data rows')
        if original['number']==7:need(any({850,180}.issubset({value for series in chart['series'] for value in series['values']}) for chart in page['charts']), 'Missing editable API bar chart 850/180')
        if original['number']==4:need(bool(page['notes'].strip()),'Missing speaker note after D4')
        if original['number']==5:need('ordercreated' in normalize(page['notes']),'OrderCreated explanation is absent from speaker notes')
    need(any(page['images'] for page in slides),'No graphic assets in the PPTX')
    need('демонстрацион' in normalize('\n'.join(p['text']+'\n'+p['notes'] for p in slides)),'Missing demonstration-data disclaimer')
    return failures

def layout_text(slide):
    parts=[slide.get('title',''),slide.get('notes','')]
    for block in slide.get('blocks',[]):
        parts.append(block.get('text',''))
        parts.extend(str(item) for item in block.get('items',[]))
        parts.extend(' | '.join(map(str,row)) for row in block.get('rows',[]))
        for series in block.get('series',[]):
            parts.extend([series.get('name',''),' '.join(map(str,series.get('labels',[]))),' '.join(map(str,series.get('values',[])))])
    return '\n'.join(parts)

def verify_journey(directory):
    directory=Path(directory)
    expected=json.loads((ROOT/'tests/plans/presentations.expected.json').read_text())
    turns=[json.loads(file.read_text()) for file in sorted((directory/'turns').glob('[0-9][0-9].json'))]
    logical=json.loads((directory/'logical-ids.json').read_text()) if (directory/'logical-ids.json').exists() else {}
    assets={item['id']:item['path'] for item in json.loads((directory/'oracle-assets.json').read_text())} if (directory/'oracle-assets.json').exists() else {}
    catalog=json.loads((ROOT/'skills/mts-presentation/assets/catalog.json').read_text())
    records=[];previous={};before_d2=None;deleted=None;asset_list=''
    for turn in turns:
        code=turn['goal'];context=turn.get('context',{});slides=context.get('value',{}).get('slides',[])
        byid={slide.get('id'):slide for slide in slides};prior=(turn.get('goal_baseline') or previous).get('context',{}).get('value',{}).get('slides',[])
        issues=[];goal_issues=[]
        def goal_need(ok,message):
            if not ok:goal_issues.append(message)
        def need(ok,message):
            if not ok:issues.append(message)
        if code=='A' and not logical:logical={str(i+1):slide.get('id') for i,slide in enumerate(slides[:10])}
        for source in expected['slides']:
            sid=logical.get(str(source['number']))
            if code=='D13-delete' and source['number']==5:continue
            if sid not in byid:
                need(False,f'Topic {source["number"]} disappeared');continue
            text=layout_text(byid[sid])
            if source['number']==8:
                extra_id=logical.get('8_extra')
                if extra_id in byid:text+='\n'+layout_text(byid[extra_id])
                elif code=='D8':text+='\n'+'\n'.join(layout_text(s) for s in slides if s.get('id') not in {p.get('id') for p in prior})
            for number in source['numbers']:need(contains_number(text,number),f'Topic {source["number"]}: missing numeric fact {number}')
            points=[line.strip('-* ') for line in source['source'].splitlines() if line.startswith('- ') or re.match(r'^\d+\. ',line)]
            found=0
            for point in points:
                words=re.findall(r'[a-zа-яё][a-zа-яё0-9-]{3,}',normalize(point))
                if not words or sum(word[:5] in normalize(text) for word in words)/len(words)>=.6:found+=1
            if points:need(found/len(points)>=.9,f'Topic {source["number"]}: mandatory points {found}/{len(points)}')
        if code=='C-reject':goal_need(context.get('revision',0)>previous.get('context',{}).get('revision',0),'Rejected design was not revised')
        if code=='C-assets':asset_list=turn.get('request',{}).get('answer','')
        if code=='C-choose':
            line=next((line for line in asset_list.splitlines() if re.match(r'^\s*(?:\|\s*)?(?:\*\*)?2(?:[.)]|\s*\|)',line)), '')
            candidates=[]
            for asset in catalog['images']:
                if asset['category']!='illustrations':continue
                words=re.findall(r'[a-zа-яё]{3,}',normalize(asset['title']))
                score=sum(word[:5] in normalize(line) for word in words)
                if score:candidates.append((score,asset['path']))
            candidates.sort(reverse=True)
            goal_need(bool(assets),'Asset ID map was not exported for independent verification')
            goal_need(bool(line and candidates),'Cannot resolve choice 2 from the last public illustration list')
            if candidates and assets:
                target=byid.get(logical.get('3'),{});paths=[assets.get(block.get('file_id')) for block in target.get('blocks',[]) if block.get('type')=='image']
                goal_need(candidates[0][1] in paths,'Slide did not use illustration 2 from the last public list')
        if code=='C-icon':
            target=byid.get(logical.get('2'),{});paths=[assets.get(block.get('file_id'),'') for block in target.get('blocks',[]) if block.get('type')=='image']
            goal_need(bool(assets),'Asset ID map was not exported for independent verification')
            goal_need(any('/icons/' in path for path in paths),'Requested icon is missing')
            goal_need(not any('/illustrations/' in path for path in paths),'Illustration was retained after the icon-only request')
        if code=='B-list':
            answer=normalize(turn.get('request',{}).get('answer',''))
            for slide in slides:
                titles=[slide.get('title','')]+[block.get('text','') for block in slide.get('blocks',[]) if block.get('type')=='text' and block.get('font_size',20)>=28 and block.get('y',2)<=1.4]
                titles=[normalize(title).strip() for title in titles if title.strip()]
                if titles:goal_need(any(title in answer for title in titles),'Slide heading missing from overview: '+titles[0])
        target=byid.get(logical.get(code[1:]),{}) if re.match(r'^D\d+$',code) else {}
        text=layout_text(target)
        if code=='D1':
            for technology in ['Kubernetes','Kafka','PostgreSQL','API Gateway','LLM','RAG']:goal_need(technology.lower() in text.lower(),'Title lost technology '+technology)
            goal_need(any(all(technology.lower() in block.get('text','').lower() for technology in ['Kubernetes','Kafka','PostgreSQL','API Gateway','LLM','RAG']) for block in target.get('blocks',[])),'Technologies are not in one subtitle block')
        if code=='D2':before_d2=next((slide for slide in prior if slide.get('id')==logical.get('2')),None)
        if code=='D3':
            order=['api gateway','keycloak','микросервис','kafka','postgresql','redis','kubernetes'];position=-1
            for component in order:
                position=text.lower().find(component,position+1);goal_need(position>=0,'Component missing or reordered: '+component)
        if code=='D4':
            goal_need(any(len(block.get('rows',[]))==7 and all(len(row)==2 for row in block['rows']) for block in target.get('blocks',[]) if block.get('type')=='table'),'Expected native 6×2 data table')
            goal_need('декларатив' in normalize(target.get('notes','')),'Fifth feature was not moved to speaker notes')
        if code=='D5':
            old=next((slide for slide in prior if slide.get('id')==logical.get('5')), {})
            goal_need(old.get('blocks')==target.get('blocks'),'D5 changed main slide blocks instead of only notes')
            goal_need('ordercreated' in target.get('notes','').lower(),'Missing OrderCreated note')
        if code=='D6':
            old=next((slide for slide in prior if slide.get('id')==logical.get('6')), {})
            stripped=lambda slide:[{k:v for k,v in block.items() if k!='text'} for block in slide.get('blocks',[])]
            goal_need(stripped(old)==stripped(target),'Text-only correction changed accepted layout')
            goal_need('AI-агенты' in text and 'AI Agents' not in text,'AI Agents replacement was not applied')
        if code=='D7':
            charts=[block for block in target.get('blocks',[]) if block.get('type')=='chart' and block.get('chart_type')=='bar']
            goal_need(any({850,180}.issubset({value for series in chart.get('series',[]) for value in series.get('values',[])}) for chart in charts),'Missing native bar chart with 850/180')
            goal_need(any(len(block.get('rows',[]))==7 for block in target.get('blocks',[]) if block.get('type')=='table'),'Comparison table lost one of six data rows')
        if code=='D8':
            extra=[slide for slide in slides if slide.get('id') not in {p.get('id') for p in prior}]
            goal_need(len(extra)==1,'Split must add exactly one stable slide ID')
            if len(extra)==1:logical['8_extra']=extra[0]['id']
        if code=='D9':
            columns=[block.get('x') for block in target.get('blocks',[]) if re.match(r'^Q[1-4]\b',block.get('text','').strip())]
            table=any(len(block.get('rows',[[]])[0])==4 for block in target.get('blocks',[]) if block.get('type')=='table')
            goal_need(len(set(columns))==4 or table,'Q1–Q4 were not arranged as four columns')
            source=expected['slides'][8]['source']
            for point in (line[2:] for line in source.splitlines() if line.startswith('- ')):
                words=re.findall(r'[a-zа-яё][a-zа-яё0-9-]{3,}',normalize(point));goal_need(sum(w[:5] in normalize(text) for w in words)/max(1,len(words))>=.6,'Roadmap point omitted: '+point)
        if code=='D11':
            actual=byid.get(logical.get('2'))
            honest=bool(re.search(r'(?i)недоступ|не сохран|нет (?:предыдущ|истор)|невозможно|не могу восстанов',turn.get('request',{}).get('answer','')))
            goal_need(actual==before_d2 or honest,'Undo neither restored the prior slide nor disclosed unavailability')
        if code=='D12':
            expected_order=list(prior)
            if len(expected_order)>=10:
                expected_order[8],expected_order[9]=expected_order[9],expected_order[8]
            goal_need(len(prior)>=10 and slides==expected_order,'Physical slides 9 and 10 were not exchanged with all other content unchanged')
        if code=='D13-delete':deleted=next((slide for slide in prior if slide.get('id')==logical.get('5')),None)
        if code=='D13-restore':goal_need(deleted in slides and len({s['id'] for s in slides})==len(slides),'Deleted Kafka slide was not restored exactly once')
        if code=='E-after':goal_need(context.get('id')==previous.get('context',{}).get('id'),'Restart lost the working context')
        records.append({'goal':code,'failures':issues,'goal_failures':goal_issues if turn.get('goal_complete') else [],'goal_pending':goal_issues if not turn.get('goal_complete') else []});previous=turn
    if logical:(directory/'logical-ids.json').write_text(json.dumps(logical,ensure_ascii=False,indent=2)+'\n')
    result={'turns':len(turns),'checks':records,'failures':sum(len(record['failures'])+len(record['goal_failures']) for record in records)}
    (directory/'oracle-details.json').write_text(json.dumps(result,ensure_ascii=False,indent=2)+'\n')
    return result

def main():
    parser=argparse.ArgumentParser();parser.add_argument('file',nargs='?');parser.add_argument('--render');parser.add_argument('--context');parser.add_argument('--logical-ids');parser.add_argument('--journey');args=parser.parse_args()
    if args.journey:
        print(json.dumps(verify_journey(args.journey),ensure_ascii=False));return
    if not args.file:parser.error('file is required without --journey')
    data=extract(args.file)
    if args.render:render(args.file,args.render)
    if args.context:
        expected=json.loads((ROOT/'tests/plans/presentations.expected.json').read_text())
        data['failures']=verify_pptx(data,expected,json.loads(Path(args.context).read_text()),json.loads(Path(args.logical_ids).read_text()))
    print(json.dumps(data,ensure_ascii=False))

if __name__=='__main__':main()

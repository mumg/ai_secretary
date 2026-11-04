"""Build the deterministic, anonymized fixtures for tests/plans/presentations.md."""
from pathlib import Path
import hashlib
import json
import re

ROOT = Path(__file__).resolve().parents[1]

def build():
    from PIL import Image, ImageDraw, ImageFont
    from pptx import Presentation
    from pptx.util import Inches, Pt
    plan = (ROOT / 'tests/plans/presentations.md').read_text(encoding='utf-8')
    source = re.search(r'## 11\..*?```markdown\n(.*?)\n```', plan, re.S).group(1)
    parts = re.split(r'^## Слайд (\d+)\. (.+)$', source, flags=re.M)
    expected_numbers = {1:['2027'],2:['14','4','99,5%','68%'],3:[],4:[],5:['12','8000','25'],6:[],7:['850','180','120','8','240','15','99,5%','99,95%','2','20','2000','12000'],8:[],9:['2027'],10:['99,95%','80%','25%','6','15']}
    slides=[]
    for i in range(1,len(parts),3):
        number=int(parts[i]); text=parts[i+2].strip()
        slides.append({'number':number,'title':parts[i+1],'source':text,'numbers':expected_numbers[number]})
    expected={'source':source,'source_sha256':hashlib.sha256(source.encode()).hexdigest(),'slides':slides,'required_components':['API Gateway','Keycloak','микросервис','Kafka','PostgreSQL','Redis','Kubernetes'],'palette':['000000','333333','FF0032','FFFFFF','EBEDF2','E2E5EB','DADDE2']}
    (ROOT/'tests/plans/presentations.expected.json').write_text(json.dumps(expected,ensure_ascii=False,indent=2)+'\n',encoding='utf-8')
    target=ROOT/'tests/plans/fixtures/presentations';target.mkdir(parents=True,exist_ok=True)
    assets=ROOT/'skills/mts-presentation/assets'
    regular=ImageFont.truetype(str(assets/'fonts/MTSSans-Regular.ttf'),34)
    bold=ImageFont.truetype(str(assets/'fonts/MTSSans-Bold.ttf'),54)
    logo=Image.open(assets/'brand/mws-logo.png').convert('RGBA')
    icon=Image.open(assets/'icons/stack-plus.png').convert('RGBA')
    controls=[]
    def draw(name,bad='',variant=0):
        image=Image.new('RGB',(1280,720),'#1033B8' if bad=='blue' else 'white')
        canvas=ImageDraw.Draw(image)
        mark=logo.copy();mark.thumbnail((112,112))
        if bad=='logo':mark=logo.resize((500,35))
        image.paste(mark,(1050 if bad!='logo' else 700,42),mark)
        title=['Платформа для роста','Изменения в цифрах','План следующего шага'][variant]
        canvas.text((70,100),title,font=bold,fill='#000000')
        for n,line in enumerate(['Один понятный результат','14 дней — этап проверки','99,95% — демонстрационная цель']):
            canvas.text((80,240 if bad=='overlap' else 240+n*90),line,font=regular,fill='#FF0032' if n==1 else '#000000')
        small=icon.copy();small.thumbnail((62,62));image.paste(small,(1100,560),small)
        image.save(target/(name+'.png'))
    for i in range(3):
        name=f'good-{i+1}';draw(name,variant=i);controls.append({'file':name+'.png','expected':'good','rubric':['style','layout','readability'][i]})
    for defect,rubric in [('blue','style'),('overlap','layout'),('logo','style')]:
        name='bad-'+defect;draw(name,defect);controls.append({'file':name+'.png','expected':'bad','rubric':rubric})
    deck=Presentation();deck.slide_width=12192000;deck.slide_height=6858000
    slide=deck.slides.add_slide(deck.slide_layouts[6]);box=slide.shapes.add_textbox(Inches(0.7),Inches(0.6),Inches(10),Inches(2));paragraph=box.text_frame.paragraphs[0];paragraph.text='Демонстрационный отклик API: 580 мс';paragraph.font.name='MTS Sans';paragraph.font.size=Pt(32)
    deck.save(target/'changed-number.pptx')
    (target/'calibration.json').write_text(json.dumps({'controls':controls,'changed_number':{'file':'changed-number.pptx','source':'Демонстрационный отклик API: 850 мс','actual':'Демонстрационный отклик API: 580 мс'}},ensure_ascii=False,indent=2)+'\n',encoding='utf-8')

if __name__=='__main__':build()

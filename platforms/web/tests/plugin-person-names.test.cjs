const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const os=require('node:os');
const path=require('node:path');
const {pathToFileURL}=require('node:url');
const {execFileSync}=require('node:child_process');
const {createHash}=require('node:crypto');
const root=path.resolve(__dirname,'../../..');

// These are fictional profiles. They retain grammatical endings, never the
// personal surnames/profile records from the reported conversations.
const cases=[
 [{firstName:'Ирина',lastName:'Тестянц'},'Ириной Тестянц'],
 [{firstName:'Юлия',lastName:'Примерих'},'Юлией Примерих'],
 [{firstName:'Павел',lastName:'Примерных'},'Павлом Примерных'],
 [{firstName:'Мария',lastName:'Тестых'},'Марией Тестых'],
 [{firstName:'Павел',lastName:'Тестянц'},'Павлом Тестянцем'],
 [{firstName:'Ирина',lastName:'Примерова'},'Ириной Примеровой'],
 [{firstName:'Павел',lastName:'Примеров'},'Павлом Примеровым'],
 [{firstName:'Павел',lastName:'Тер-Примеров'},'Павлом Тер-Примеровым'],
 [{firstName:'Ирина',lastName:'Тестянц-Примерова'},'Ириной Тестянц-Примеровой'],
 [{firstName:'Павел',lastName:'Тестрих'},'Павлом Тестрихом'],
 [{firstName:'Ирина',lastName:'Тестрих'},'Ириной Тестрих'],
 [{firstName:'Ким',lastName:'Тестянц'},'Ким Тестянц'],
 [{firstName:'Саша',lastName:'Примеров'},'Сашей Примеров'],
 [{firstName:'Саша',middleName:'Примерович',lastName:'Тестянц'},'Сашей Примеровичем Тестянцем'],
 [{firstName:'Ким',lastName:'Тестянц',grammaticalGender:'female'},'Ким Тестянц'],
 [{firstName:'Ким',lastName:'Тестянц',grammaticalGender:'male'},'Кимом Тестянцем'],
 [{firstName:'ПАВЕЛ',lastName:'ПРИМЕРНЫХ'},'ПАВЛОМ ПРИМЕРНЫХ'],
 [{firstName:'John',lastName:'Smith'},'John Smith'],
 [{displayName:'Примеров Павел Сергеевич'},'Примеровым Павлом Сергеевичем'],
 [{displayName:'Ирина Тестянц'},'Ириной Тестянц'],
 [{displayName:'Павел Примерных'},'Павлом Примерных'],
 [{displayName:'И. Тестянц'},'И. Тестянц'],
 [{displayName:'Неопределённая многословная подпись источника'},'Неопределённая многословная подпись источника'],
];

test('shared person-name formatter respects surname roles, grammatical uncertainty and source names',async()=>{
 const notice=await fs.readFile(path.join(root,'plugin-sdk/person-name-rules.NOTICE.md'),'utf8');
 for(const name of ['person-name-rules.json','person-name-gender.json','person-name-rules.LICENSE']){
  const bytes=await fs.readFile(path.join(root,'plugin-sdk',name));
  assert.ok(notice.includes(createHash('sha256').update(bytes).digest('hex')),'pinned linguistic data changed without provenance');
 }
 const {instrumentalPersonName}=await import(pathToFileURL(path.join(root,'plugin-sdk/person-names.mjs')));
 for(const [person,expected] of cases){
  const before=structuredClone(person);Object.freeze(person);
  assert.equal(instrumentalPersonName(person),expected,JSON.stringify(person));
  assert.deepEqual(person,before);
 }
 assert.equal(instrumentalPersonName(null),'');
 assert.equal(instrumentalPersonName({}),'');
 const conflict={firstName:'Ирина',middleName:'Примерович',lastName:'Тестянц'};
 assert.ok(instrumentalPersonName(conflict).endsWith(' Тестянц'));
});

test('packaged MTS plugin includes the shared formatter and pinned rules without development paths',async t=>{
 const temporary=await fs.mkdtemp(path.join(os.tmpdir(),'secretary-name-package-'));
 t.after(()=>fs.rm(temporary,{recursive:true,force:true}));
 const archive=path.join(temporary,'mts.secretary-plugin'),unpacked=path.join(temporary,'unpacked');
 execFileSync('python3',[path.join(root,'plugins/mts_link/build_plugin.py'),'--output',archive]);
 execFileSync('python3',['-c',`import zipfile,json,hashlib,sys,runpy
with zipfile.ZipFile(sys.argv[1]) as archive:
 manifest=json.loads(archive.read('manifest.json'))
 assert manifest['version']==runpy.run_path(sys.argv[3])['VERSION']
 for name,digest in manifest['sha256'].items():
  assert hashlib.sha256(archive.read(name)).hexdigest()==digest
 archive.extractall(sys.argv[2])`,archive,unpacked,path.join(root,'plugins/mts_link/build_plugin.py')]);
 const module=await import(pathToFileURL(path.join(unpacked,'chat.mjs')));
 for(const [person,expected] of cases.filter(([person])=>person.grammaticalGender==null)){
  assert.equal(module.personalChatTitle(person),'Чат с '+expected);
 }
 assert.equal(module.personalChatTitle({firstName:'Ирина',lastName:'Тестянц',displayName:'synthetic.login'}),'Чат с Ириной Тестянц');
});

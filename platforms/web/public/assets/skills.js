(function(root){
 'use strict';
 function mountSkills(panel,{api,tr=s=>s,confirm=message=>root.confirm(message)}={}){
  const d=panel.ownerDocument,el=(tag,text,cls)=>{const n=d.createElement(tag);if(text!==undefined)n.textContent=text;if(cls)n.className=cls;return n;};
  panel.replaceChildren();panel.append(el('h2',tr('Скиллы')),el('p',tr('Установите методики работы, стили и ресурсы. Скиллы используют инструменты подключённых плагинов.')));
  const form=el('form'),label=el('label',tr('Пакет скилла')),input=el('input');input.type='file';input.accept='.md,.zip,.secretary-skill';input.required=true;input.dataset.skillUpload='';label.append(input);
  const inspect=el('button',tr('Проверить пакет'));inspect.type='submit';form.append(label,inspect);panel.append(form);
  const message=el('p');message.setAttribute('role','status');message.dataset.skillMessage='';panel.append(message);
  const preview=el('section');preview.hidden=true;preview.dataset.skillPreview='';panel.append(preview);
  const list=el('div',undefined,'skill-list');list.dataset.skillList='';panel.append(list);
  const details=el('section');details.hidden=true;details.dataset.skillDetails='';panel.append(details);
  let serial=0,selected=null;
  const showError=e=>{message.textContent=e.message;message.className='error';};
  function dependencies(data,container){
   if(!(data.requirements?.tools||[]).length){container.append(el('p',tr('Зависимости не объявлены; нужные возможности определяются по инструкциям.')));return;}
   const missing=data.dependencies?.missing_tools||[];
   const p=el('p',tr(missing.length?'Недостающие инструменты':'Заявленные инструменты доступны'));if(missing.length)p.className='error';container.append(p);
   for(const item of missing)container.append(el('p',`${item.package_id}:${item.tool_id}`));
  }
  function instructions(text,container,files=[]){
   const view=el('div',undefined,'skill-instructions');
   if(root.markdownit){const md=root.markdownit({html:false,linkify:false});md.renderer.rules.image=(tokens,i)=>md.utils.escapeHtml(tokens[i].content||'');view.innerHTML=md.render(text||'');}
   else{view.textContent=text||'';view.style.whiteSpace='pre-wrap';}
   for(const link of view.querySelectorAll('a[href]')){
    const href=link.getAttribute('href');
    if(/^(https?:|mailto:|#)/i.test(href)){link.rel='noopener noreferrer';continue;}
    let resource;try{resource=decodeURIComponent(href.split(/[?#]/)[0]).replace(/^\.\//,'');}catch{}
    const file=files.find(f=>f.path===resource&&f.id);
    if(file){link.href='/api/v1/admin/skill-files/'+encodeURIComponent(file.id);link.download=file.path.split('/').pop();}
    else link.removeAttribute('href');
   }
   container.append(view);
  }
  async function load(){
   try{
    const data=await api('/skills');list.replaceChildren();
    if(!data.items.length)list.append(el('p',tr('Скиллы пока не установлены')));
    for(const skill of data.items){
     const card=el('article',undefined,'source-card');card.append(el('h3',skill.id),el('p',skill.description),el('p',tr(skill.enabled?'Включён':'Выключен')));dependencies(skill,card);
     const actions=el('div',undefined,'card-actions');
     const view=el('button',tr('Открыть')),toggle=el('button',tr(skill.enabled?'Выключить':'Включить')),remove=el('button',tr('Удалить'),'danger');
     for(const button of [view,toggle,remove])button.type='button';
     view.dataset.skillOpen=skill.id;toggle.dataset.skillToggle=skill.id;remove.dataset.skillDelete=skill.id;
     view.onclick=async()=>{view.disabled=true;try{const data=await api('/skills/'+encodeURIComponent(skill.id));details.replaceChildren();details.hidden=false;
      const back=el('button',tr('Назад'));back.type='button';back.onclick=()=>{details.hidden=true;list.hidden=false;};details.append(back,el('h3',data.id));dependencies(data,details);instructions(data.instructions,details,data.files);
      const files=el('ul');for(const file of data.files||[]){const row=el('li'),link=el('a',file.path);link.href='/api/v1/admin/skill-files/'+encodeURIComponent(file.id);link.download=file.path.split('/').pop();row.append(link,el('span',` · ${Math.ceil(file.size_bytes/1024)} KB`));files.append(row);}details.append(el('h4',tr('Ресурсы')),files);list.hidden=true;
     }catch(e){showError(e);}finally{view.disabled=false;}};
     toggle.onclick=async()=>{toggle.disabled=true;try{await api('/skills/'+encodeURIComponent(skill.id),{method:'PATCH',body:JSON.stringify({enabled:!skill.enabled})});await load();}catch(e){showError(e);toggle.disabled=false;}};
     remove.onclick=async()=>{if(!confirm(tr('Удалить скилл «{0}» и его ресурсы?',skill.id)))return;remove.disabled=true;try{await api('/skills/'+encodeURIComponent(skill.id),{method:'DELETE'});await load();}catch(e){showError(e);remove.disabled=false;}};
     actions.append(view,toggle,remove);card.append(actions);list.append(card);
    }
   }catch(e){showError(e);}
  }
  input.onchange=()=>{serial++;selected=null;preview.hidden=true;preview.replaceChildren();inspect.disabled=false;};
  form.onsubmit=async event=>{
   event.preventDefault();const file=input.files?.[0];if(!file)return;const requestSerial=++serial;inspect.disabled=true;preview.hidden=true;selected=null;message.textContent='';message.className='';
   try{
    if(file.size>32*1024*1024)throw Error(tr('Пакет скилла не должен превышать 32 МиБ'));
    const data=await api('/skills/packages?preview=true',{method:'POST',headers:{'Content-Type':'application/octet-stream'},body:file});if(requestSerial!==serial)return;
    selected={file,data};preview.replaceChildren();preview.hidden=false;preview.append(el('h3',data.id),el('p',data.description));dependencies(data,preview);instructions(data.instructions,preview);
    const files=el('ul');for(const asset of data.files||[])files.append(el('li',`${asset.path} · ${Math.ceil(asset.size_bytes/1024)} KB`));preview.append(files);
    const install=el('button',tr(data.existing?'Обновить скилл':'Установить скилл'));install.type='button';install.dataset.skillInstall='';preview.append(install);
    install.onclick=async()=>{
     if(requestSerial!==serial||!selected)return;install.disabled=true;input.disabled=true;inspect.disabled=true;
     try{const suffix=data.existing?'?replace_digest='+encodeURIComponent(data.existing.digest):'';await api('/skills/packages'+suffix,{method:'POST',headers:{'Content-Type':'application/octet-stream'},body:file});
      preview.hidden=true;preview.replaceChildren();selected=null;form.reset();message.textContent=tr('Скилл сохранён');message.className='';details.hidden=true;list.hidden=false;await load();
     }catch(e){showError(e);install.disabled=false;}finally{input.disabled=false;inspect.disabled=false;}
    };
   }catch(e){if(requestSerial===serial)showError(e);}finally{if(requestSerial===serial)inspect.disabled=false;}
  };
  void load();return {load};
 }
 root.SecretarySkills={mount:mountSkills};
 if(typeof module!=='undefined')module.exports={mountSkills};
 const panel=root.document?.getElementById('skills');
 if(panel){const tr=(...args)=>root.SecretaryI18n?.t?.(...args)||args[0];const api=async(path,options={})=>{const response=await fetch('/api/v1/admin'+path,{credentials:'same-origin',...options,headers:{'Content-Type':'application/json',...options.headers}});const data=response.status===204?null:await response.json();if(!response.ok)throw Error(data?.detail||response.status);return data;};const controller=mountSkills(panel,{api,tr});root.document.querySelector('[data-panel="skills"]')?.addEventListener('click',controller.load);}
})(globalThis);

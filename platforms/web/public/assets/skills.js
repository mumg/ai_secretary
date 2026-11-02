(function(root){
 'use strict';
 let sequence=0;
 const normalizeAddress=value=>{
  const address=value.trim();
  return /^[a-z0-9][a-z0-9_.-]*\/[a-z0-9][a-z0-9_.-]*\/?$/i.test(address)?'https://github.com/'+address.replace(/\/$/,''):address;
 };
 function mountSkills(panel,{api,tr=s=>s,confirm=message=>root.confirm(message)}={}){
  const d=panel.ownerDocument,el=(tag,text,cls)=>{const n=d.createElement(tag);if(text!==undefined)n.textContent=text;if(cls)n.className=cls;return n;};
  const button=(text,action,cls)=>{const n=el('button',tr(text),cls);n.type='button';n.onclick=action;return n;};
  panel.replaceChildren(el('h2',tr('Навыки')));
  const tabs=el('div',undefined,'connection-tabs skill-tabs');tabs.setAttribute('role','tablist');tabs.setAttribute('aria-label',tr('Навыки'));
  const id='skill-page-'+(++sequence),pages={},tabButtons={};
  for(const [key,title] of [['skills','Навыки'],['install','Установка']]){
   const tab=button(title,()=>selectTab(key),'tab');tab.id=id+'-'+key+'-tab';tab.dataset.skillTab=key;tab.setAttribute('role','tab');tab.setAttribute('aria-controls',id+'-'+key);
   const page=el('section');page.id=id+'-'+key;page.dataset.skillPage=key;page.setAttribute('role','tabpanel');page.setAttribute('aria-labelledby',tab.id);
   tabs.append(tab);pages[key]=page;tabButtons[key]=tab;
   tab.onkeydown=event=>{if(!['ArrowLeft','ArrowRight','Home','End'].includes(event.key))return;event.preventDefault();const next=event.key==='Home'?'skills':event.key==='End'?'install':key==='skills'?'install':'skills';selectTab(next);tabButtons[next].focus();};
  }
  panel.append(tabs,pages.skills,pages.install);
  function selectTab(key){for(const name of Object.keys(pages)){pages[name].hidden=name!==key;tabButtons[name].setAttribute('aria-selected',String(name===key));tabButtons[name].tabIndex=name===key?0:-1;}}
  selectTab('skills');
  const installedMessage=el('p');installedMessage.setAttribute('role','status');installedMessage.dataset.skillMessage='';pages.skills.append(installedMessage);
  const list=el('div',undefined,'skill-list');list.dataset.skillList='';pages.skills.append(list);
  const details=el('section');details.hidden=true;details.dataset.skillDetails='';pages.skills.append(details);
  const form=el('form',undefined,'skill-upload-form');form.dataset.skillPackageForm='';
  const input=el('input');input.type='file';input.accept='.md,.zip';input.required=true;input.dataset.skillUpload='';input.setAttribute('aria-label',tr('Пакет навыка'));
  const install=el('button',tr('Установить пакет'),'primary');install.type='submit';install.dataset.skillInstall='';form.append(input,install);pages.install.append(form);
  const uploadMessage=el('div');uploadMessage.setAttribute('role','status');uploadMessage.dataset.skillUploadMessage='';pages.install.append(uploadMessage);
  let serial=0,loadSerial=0,installed=[];
  const showError=(container,error)=>{container.textContent=error.message;container.className='error';};
  function dependencies(data,container){
   for(const issue of data.compatibility?.issues||[])container.append(el('p',issue,'error'));
   for(const warning of data.compatibility?.warnings||[])container.append(el('p',warning));
   const missing=data.dependencies?.missing_tools||[];
   if(missing.length){container.append(el('p',tr('Недостающие инструменты'),'error'));for(const item of missing)container.append(el('p',`${item.package_id}:${item.tool_id}`));}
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
    if(file){link.href='/api/v1/admin/skill-files/'+encodeURIComponent(file.id);link.download=file.path.split('/').pop();}else link.removeAttribute('href');
   }
   container.append(view);
  }
  async function load(){
   const revision=++loadSerial;
   try{
    const data=await api('/skills');if(revision!==loadSerial)return;installed=data.items;list.replaceChildren();
    if(!installed.length)list.append(el('p',tr('Навыки пока не установлены')));
    for(const skill of installed){
     const card=el('article',undefined,'source-card');card.append(el('h3',skill.id),el('p',skill.description),el('p',tr(skill.enabled?'Включён':'Выключен')));dependencies(skill,card);
     const actions=el('div',undefined,'card-actions');
     const view=button('Открыть'),toggle=button(skill.enabled?'Выключить':'Включить'),remove=button('Удалить',null,'danger');
     view.dataset.skillOpen=skill.id;toggle.dataset.skillToggle=skill.id;remove.dataset.skillDelete=skill.id;
     view.onclick=async()=>{view.disabled=true;try{
      const data=await api('/skills/'+encodeURIComponent(skill.id));details.replaceChildren();details.hidden=false;
      const back=button('Назад',()=>{details.hidden=true;list.hidden=false;});details.append(back,el('h3',data.id));dependencies(data,details);instructions(data.instructions,details,data.files);
      const files=el('ul');for(const file of data.files||[]){const row=el('li'),link=el('a',file.path);link.href='/api/v1/admin/skill-files/'+encodeURIComponent(file.id);link.download=file.path.split('/').pop();row.append(link,el('span',` · ${Math.ceil(file.size_bytes/1024)} KB`));files.append(row);}details.append(el('h4',tr('Ресурсы')),files);list.hidden=true;
     }catch(error){showError(installedMessage,error);}finally{view.disabled=false;}};
     toggle.onclick=async()=>{toggle.disabled=true;try{await api('/skills/'+encodeURIComponent(skill.id),{method:'PATCH',body:JSON.stringify({enabled:!skill.enabled})});await load();}catch(error){showError(installedMessage,error);toggle.disabled=false;}};
     remove.onclick=async()=>{if(!confirm(tr('Удалить навык «{0}» и его ресурсы?',skill.id)))return;remove.disabled=true;try{await api('/skills/'+encodeURIComponent(skill.id),{method:'DELETE'});details.hidden=true;list.hidden=false;await load();await catalogs.refreshItems();}catch(error){showError(installedMessage,error);remove.disabled=false;}};
     actions.append(view,toggle,remove);card.append(actions);list.append(card);
    }
   }catch(error){showError(installedMessage,error);}
  }
  function checkCompatibility(data){if(data.compatibility?.installable===false)throw Error((data.compatibility.issues||[]).join('; ')||tr('Навык несовместим'));}
  function replacement(data){return !data.existing||data.existing.digest===data.digest||confirm(tr('Заменить установленный навык «{0}»?',data.id));}
  input.onchange=()=>{serial++;uploadMessage.replaceChildren();uploadMessage.className='';};
  form.onsubmit=async event=>{
   event.preventDefault();const file=input.files?.[0];if(!file||install.disabled)return;const request=++serial;install.disabled=true;uploadMessage.replaceChildren();uploadMessage.className='';
   try{
    if(file.size>32*1024*1024)throw Error(tr('Пакет навыка не должен превышать 32 МиБ'));
    const data=await api('/skills/packages?preview=true',{method:'POST',headers:{'Content-Type':'application/octet-stream'},body:file});if(request!==serial)return;
    checkCompatibility(data);if(!replacement(data))return;input.disabled=true;
    const suffix=data.existing?'?replace_digest='+encodeURIComponent(data.existing.digest):'';
    await api('/skills/packages'+suffix,{method:'POST',headers:{'Content-Type':'application/octet-stream'},body:file});
    form.reset();uploadMessage.textContent=tr('Навык сохранён');dependencies(data,uploadMessage);details.hidden=true;list.hidden=false;await load();await catalogs.refreshItems();
   }catch(error){if(request===serial)showError(uploadMessage,error);}finally{input.disabled=false;install.disabled=false;}
  };
  const catalogs=mountSkillCatalogs(pages.install,{api,tr,confirm,onChanged:async()=>{details.hidden=true;details.replaceChildren();list.hidden=false;await load();},checkCompatibility,replacement});
  void load();return {load:async()=>{await load();await catalogs.load();}};
 }

 function mountSkillCatalogs(panel,{api,tr,confirm,onChanged,checkCompatibility,replacement}){
  const d=panel.ownerDocument,el=(tag,text,cls)=>{const n=d.createElement(tag);if(text!==undefined)n.textContent=text;if(cls)n.className=cls;return n;};
  const button=(text,action,cls)=>{const n=el('button',tr(text),cls);n.type='button';n.onclick=action;return n;};
  const section=el('section',undefined,'skill-catalogs');section.dataset.skillCatalogs='';panel.append(section);
  const heading=el('div',undefined,'skill-catalog-heading'),title=el('h3',tr('Каталоги навыков')),add=button('Добавить каталог',()=>openCatalog(),'primary');add.dataset.catalogAdd='';heading.append(title,add);section.append(heading);
  const message=el('p');message.setAttribute('role','status');message.dataset.catalogMessage='';section.append(message);
  const cards=el('div',undefined,'skill-catalog-list');cards.dataset.catalogList='';section.append(cards);
  const entries=el('section');entries.dataset.catalogItems='';entries.hidden=true;section.append(entries);
  const dialog=el('dialog',undefined,'skill-catalog-dialog');dialog.dataset.catalogDialog='';dialog.setAttribute('aria-labelledby','catalog-dialog-title-'+sequence);section.append(dialog);
  const form=el('form');form.dataset.catalogForm='';dialog.append(form);
  const dialogHeading=el('div',undefined,'dialog-heading'),dialogTitle=el('h2',tr('Добавить каталог'));dialogTitle.id='catalog-dialog-title-'+sequence;
  const close=button('×',closeCatalog,'icon-button');close.setAttribute('aria-label',tr('Закрыть'));dialogHeading.append(dialogTitle,close);form.append(dialogHeading);
  const field=(container,title,type,name)=>{const label=el('label',tr(title)),input=el('input');input.type=type;input.name=name;label.append(input);container.append(label);return input;};
  const name=field(form,'Название каталога','text','name'),url=field(form,'URL или org/repo','text','url');url.required=true;url.placeholder='org/repo или https://github.com/org/repo';url.inputMode='url';url.autocomplete='off';url.spellcheck=false;
  const providerHint=el('p',tr('GitHub: org/repo или полный URL. GitLab: URL репозитория и настроенный источник плагина.'));providerHint.dataset.catalogProvider='';form.append(providerHint);
  const proxyDetails=el('details'),proxySummary=el('summary',tr('Прокси'));proxyDetails.append(proxySummary);form.append(proxyDetails);
  const modeLabel=el('label',tr('Прокси')),mode=el('select');mode.name='proxy_mode';
  for(const [value,text] of [['system','Системный прокси'],['direct','Без прокси'],['custom','Указать прокси']]){const option=el('option',tr(text));option.value=value;mode.append(option);}modeLabel.append(mode);proxyDetails.append(modeLabel);
  const proxy=el('fieldset');proxy.hidden=true;proxyDetails.append(proxy);
  const proxyURL=field(proxy,'Адрес HTTP(S)-прокси','url','proxy_url'),username=field(proxy,'Логин прокси','text','proxy_username'),password=field(proxy,'Пароль прокси','password','proxy_password');password.autocomplete='new-password';
  const authLabel=el('label',tr('Аутентификация прокси')),auth=el('select');auth.name='proxy_auth_mode';
  for(const [value,text] of [['none','Без аутентификации'],['basic','Basic'],['ntlm','NTLM']]){const option=el('option',tr(text));option.value=value;auth.append(option);}authLabel.append(auth);proxy.append(authLabel);
  const clear=field(proxy,'Удалить сохранённый пароль прокси','checkbox','clear_password');clear.parentElement.className='proxy-clear-password';
  mode.onchange=()=>{proxy.hidden=mode.value!=='custom';};
  const formError=el('p',undefined,'form-error');formError.hidden=true;formError.setAttribute('role','alert');form.append(formError);
  const actions=el('div',undefined,'dialog-actions'),cancel=button('Отмена',closeCatalog),submit=el('button',tr('Добавить каталог'),'primary');submit.type='submit';actions.append(cancel,submit);form.append(actions);
  let editing=null,saving=false,timer=null,loadSerial=0,itemSerial=0,selected=null,providerTargets=[],catalogs=[],items=[];
  const busy=new Set();
  function closeCatalog(){if(saving)return;if(typeof dialog.close==='function')dialog.close();else dialog.removeAttribute('open');}
  dialog.addEventListener('cancel',event=>{if(saving)event.preventDefault();});
  function matchProvider(){let target;try{const address=new URL(normalizeAddress(url.value));target=providerTargets.find(item=>{const base=new URL(item.origin),prefix=base.pathname.replace(/\/$/,'');return address.origin===base.origin&&(address.pathname===prefix||address.pathname.startsWith(prefix+'/'));});}catch{}
   providerHint.textContent=target?tr('Будет использовано подключение «{0}».',target.label):tr('GitHub: org/repo или полный URL. GitLab: URL репозитория и настроенный источник плагина.');
  }
  url.oninput=matchProvider;
  async function providers(){try{providerTargets=(await api('/skill-catalog-providers')).items||[];providerTargets.sort((a,b)=>b.origin.length-a.origin.length);matchProvider();}catch{providerTargets=[];}}
  function openCatalog(catalog){
   if(saving)return;editing=catalog?.id||null;form.reset();formError.hidden=true;formError.textContent='';
   name.value=catalog?.name||'';url.value=catalog?.url||'';mode.value=catalog?.proxy?.mode||'system';mode.onchange();proxyDetails.open=mode.value==='custom';
   proxyURL.value=catalog?.proxy?.url||'';username.value=catalog?.proxy?.username||'';auth.value=catalog?.proxy?.auth_mode||'none';password.placeholder=catalog?.proxy?.password_set?tr('Пароль сохранён'):'';
   dialogTitle.textContent=tr(catalog?'Изменить каталог':'Добавить каталог');submit.textContent=tr(catalog?'Сохранить каталог':'Добавить каталог');matchProvider();void providers();
   if(typeof dialog.showModal==='function'){if(!dialog.open)dialog.showModal();}else dialog.setAttribute('open','');url.focus();
  }
  const error=error=>{message.textContent=error.message;message.className='error';};
  const status=catalog=>tr(catalog.status==='pending'?'Сканирование каталога…':catalog.status==='ready'?'Каталог просканирован':'Ошибка сканирования');
  function back(){itemSerial++;selected=null;entries.replaceChildren();entries.hidden=true;cards.hidden=false;}
  async function catalogAction(catalog,action){
   if(action==='edit'){openCatalog(catalog);return;}
   if(action==='remove'&&!confirm(tr('Удалить каталог? Установленные навыки сохранятся.')))return;
   try{await api('/skill-catalogs/'+encodeURIComponent(catalog.id)+(action==='scan'?'/scan':''),{method:action==='scan'?'POST':'DELETE',...(action==='scan'?{body:'{}'}:{})});if(action==='remove'&&selected?.id===catalog.id)back();await load();}catch(e){error(e);}
  }
  function catalogActions(catalog){const group=el('div',undefined,'card-actions');
   for(const [action,title] of [['scan','Обновить'],['edit','Изменить'],['remove','Удалить']]){const control=button(title,()=>catalogAction(catalog,action),action==='remove'?'danger':undefined);control.dataset.catalogAction=action;control.dataset.catalogId=catalog.id;control.disabled=action==='scan'&&catalog.status==='pending';group.append(control);}return group;
  }
  function renderItems(){
   if(!selected)return;entries.replaceChildren();entries.hidden=false;cards.hidden=true;
   const catalog=selected,header=el('div',undefined,'skill-catalog-heading'),backButton=button('Назад к каталогам',back);backButton.dataset.catalogBack='';header.append(el('h4',catalog.name),backButton);entries.append(header,el('p',catalog.url,'skill-catalog-url'),catalogActions(catalog));
   if(catalog.status!=='ready')entries.append(el('p',status(catalog)));
   if(catalog.last_error)entries.append(el('p',catalog.last_error,'error'));
   if(!items.length){if(catalog.status!=='pending')entries.append(el('p',tr('В каталоге пока нет проверенных навыков')));return;}
   const wrap=el('div',undefined,'skill-table-wrap'),table=el('table',undefined,'skill-catalog-table');table.setAttribute('aria-label',tr('Навыки каталога «{0}»',catalog.name));
   const head=el('thead'),headRow=el('tr');for(const text of ['Навык','Что делает','Совместимость','Действие']){const th=el('th',tr(text));th.scope='col';headRow.append(th);}head.append(headRow);table.append(head);
   const body=el('tbody');table.append(body);wrap.append(table);entries.append(wrap);
   for(const item of items){
    const installed=item.installed,blocked=item.compatibility?.installable===false,row=el('tr',undefined,installed?'is-installed':undefined);row.dataset.catalogRow=item.item_key;
    const title=el('td'),description=el('td',item.description||'—'),compatibility=el('td'),action=el('td');title.append(el('strong',item.name));
    if(installed)title.append(el('span',tr('Установлен'),'badge skill-installed'));
    const state=blocked?'Несовместим':item.compatibility?.ready===false?'Нужны инструменты':'Совместим';compatibility.append(el('span',tr(state),blocked?'error':undefined));
    for(const issue of item.compatibility?.issues||[])compatibility.append(el('p',issue,'error'));
    for(const dependency of item.dependencies?.missing_tools||[])compatibility.append(el('p',`${dependency.package_id}:${dependency.tool_id}`));
    const key=catalog.id+':'+item.item_key,control=button(installed?'Удалить':'Установить',null,installed?'danger':'primary');control.dataset.catalogItem=item.item_key;control.dataset.catalogOperation=installed?'remove':'install';control.disabled=busy.has(key)||!installed&&blocked;action.append(control);row.append(title,description,compatibility,action);body.append(row);
    control.onclick=async()=>{
     if(busy.has(key))return;
     if(installed&&!confirm(tr('Удалить навык «{0}» и его ресурсы?',installed.id||item.name)))return;
     busy.add(key);control.disabled=true;message.textContent='';message.className='';
     try{
      if(installed)await api('/skills/'+encodeURIComponent(installed.id||item.name),{method:'DELETE'});
      else{const path='/skill-catalogs/'+encodeURIComponent(catalog.id)+'/items/'+encodeURIComponent(item.item_key),preview=await api(path+'/preview',{method:'POST',body:'{}'});checkCompatibility(preview);if(!replacement(preview))return;
       await api(path+'/install',{method:'POST',body:JSON.stringify({digest:preview.digest,...(preview.existing?{replace_digest:preview.existing.digest}:{})})});}
      await onChanged();await refreshItems();
     }catch(e){error(e);}finally{busy.delete(key);control.disabled=!installed&&blocked;if(selected)renderItems();}
    };
   }
  }
  async function showItems(id){
   const revision=++itemSerial;
   try{const data=await api('/skill-catalogs/'+encodeURIComponent(id)+'/items');if(revision!==itemSerial)return;selected=data.catalog;items=data.items;renderItems();}catch(e){if(revision===itemSerial)error(e);}
  }
  async function refreshItems(){if(selected)await showItems(selected.id);}
  async function load(){
   const revision=++loadSerial;if(timer){root.clearTimeout(timer);timer=null;}
   try{const data=await api('/skill-catalogs');if(revision!==loadSerial)return;catalogs=data.items;cards.replaceChildren();
    if(!catalogs.length)cards.append(el('p',tr('Каталоги пока не подключены')));
    for(const catalog of catalogs){const card=el('article',undefined,'source-card skill-catalog-card'),open=button('',()=>showItems(catalog.id),'skill-catalog-open');open.dataset.catalogAction='view';open.dataset.catalogId=catalog.id;
     open.append(el('strong',catalog.name),el('span',catalog.url,'skill-catalog-url'),el('span',status(catalog),'muted'));card.append(open,catalogActions(catalog));cards.append(card);}
    if(selected){const current=catalogs.find(catalog=>catalog.id===selected.id);if(!current)back();else{selected=current;await refreshItems();}}
    if(catalogs.some(catalog=>catalog.status==='pending'))timer=root.setTimeout(()=>{if(panel.isConnected)void load();},1500);
   }catch(e){if(revision===loadSerial)error(e);}
  }
  form.onsubmit=async event=>{
   event.preventDefault();if(saving)return;saving=true;submit.disabled=true;add.disabled=true;close.disabled=true;cancel.disabled=true;formError.hidden=true;
   try{
    const address=normalizeAddress(url.value);let parsed;try{parsed=new URL(address);}catch{throw Error(tr('Укажите URL каталога или org/repo для GitHub'));}if(!['https:','http:'].includes(parsed.protocol)||parsed.username||parsed.password||parsed.hash)throw Error(tr('Укажите URL каталога или org/repo для GitHub'));
    const body={name:name.value.trim()||parsed.pathname.split('/').filter(Boolean).join('/').slice(0,200)||parsed.hostname.slice(0,200),url:address,
     proxy:{mode:mode.value,url:proxyURL.value.trim(),username:username.value.trim(),password:password.value,auth_mode:auth.value,clear_password:clear.checked}};
    const saved=await api('/skill-catalogs'+(editing?'/'+encodeURIComponent(editing):''),{method:editing?'PATCH':'POST',body:JSON.stringify(body)});
    saving=false;closeCatalog();await load();await showItems(saved.id);message.textContent='';message.className='';
   }catch(e){formError.textContent=e.message;formError.hidden=false;}finally{saving=false;submit.disabled=false;add.disabled=false;close.disabled=false;cancel.disabled=false;}
  };
  void providers();void load();return {load,refreshItems};
 }
 root.SecretarySkills={mount:mountSkills};
 if(typeof module!=='undefined')module.exports={mountSkills};
 const panel=root.document?.getElementById('skills');
 if(panel){const tr=(...args)=>root.SecretaryI18n?.t?.(...args)||args[0];const api=async(path,options={})=>{const response=await fetch('/api/v1/admin'+path,{credentials:'same-origin',...options,headers:{'Content-Type':'application/json',...options.headers}});const data=response.status===204?null:await response.json();if(!response.ok)throw Error(data?.detail||response.status);return data;};const controller=mountSkills(panel,{api,tr});root.document.querySelector('[data-panel="skills"]')?.addEventListener('click',controller.load);}
})(globalThis);

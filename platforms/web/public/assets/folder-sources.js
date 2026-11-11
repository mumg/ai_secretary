/* The browser lists server directories; selected roots become independent sources. */
(() => {
  'use strict';
  const $=id=>document.getElementById(id), t=globalThis.SecretaryI18n?.t || (s=>s);
  if (!$('folderSourceDialog')) return;
  const escape=s=>String(s??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  let editing=null, current='', parent='', serial=0, busy=false;
  const selected=new Map();
  async function api(path,options={}) {
    const r=await fetch('/api/v1/admin'+path,{credentials:'same-origin',...options,headers:{'Content-Type':'application/json'}});
    if(!r.ok){const data=await r.json().catch(()=>({}));throw new Error(data.detail||t('Ошибка загрузки'));}return r.status===204?null:r.json();
  }
  function renderSelected(){
    $('folderSelectedList').innerHTML=[...selected.keys()].map(path=>`<p>${escape(path)} <button type="button" data-remove-folder="${escape(path)}">${t('Убрать')}</button></p>`).join('') || `<p>${t('Папки не выбраны')}</p>`;
    $('folderBrowseList').querySelectorAll('[data-select-folder]').forEach(input=>{input.checked=selected.has(input.dataset.selectFolder);});
    $('folderSourceSave').disabled=busy || (!editing && !selected.size);
  }
  async function browse(path='') {
    const generation=++serial;
    $('folderBrowseGo').disabled=true; $('folderSelectCurrent').disabled=true;
    try {
      const data=await api('/folders/browse?'+new URLSearchParams({path}));
      if(generation!==serial)return;
      current=data.path;parent=data.parent;$('folderBrowsePath').value=current;
      $('folderBrowseUp').disabled=current===parent;
      $('folderBrowseList').innerHTML=data.items.map(item=>`<div class="folder-browser-row"><label><input type="checkbox" data-select-folder="${escape(item.path)}"><span>${escape(item.name)}</span></label><button type="button" data-open-folder="${escape(item.path)}">${t('Открыть')}</button></div>`).join('')||`<p>${t('Вложенных папок нет')}</p>`;
      $('folderSourceError').textContent='';renderSelected();
      $('folderSelectCurrent').disabled=false;
    } catch(error){if(generation===serial)$('folderSourceError').textContent=error.message;}
    finally{if(generation===serial)$('folderBrowseGo').disabled=false;}
  }
  async function open(source=null) {
    editing=source;selected.clear();current='';parent='';serial++;
    $('folderSourceForm').reset();$('folderSourceError').textContent='';
    $('folderBrowser').hidden=Boolean(source);$('folderEditFields').hidden=!source;
    $('folderSourceTitle').textContent=t(source?'Изменить источник-папку':'Подключить папки');
    $('folderSourceSave').textContent=t(source?'Сохранить источник':'Подключить выбранные папки');
    $('folderSourceLabel').value=source?.label||'';$('folderSourceLabel').required=Boolean(source);
    $('folderSourceEnabled').checked=source?.enabled??true;
    $('folderSourceRoot').textContent=source?.settings.root||'';
    $('folderSourceExcludes').value=(source?.settings.excludes||[]).join('\n');
    $('folderSourceIncludeCode').checked=Boolean(source?.settings.include_code);
    $('folderSourceAnalyzeDocuments').checked=source ? Boolean(source.settings.analyze_documents) : true;
    $('folderBrowseList').replaceChildren();renderSelected();
    $('folderSourceDialog').showModal();
    const generation=serial;
    try {
      const projects=await api('/tags');if(generation!==serial)return;
      $('folderSourceProject').innerHTML=`<option value="">${t('Общее пространство')}</option>`+projects.map(p=>`<option value="${escape(p.id)}">${escape(p.path||p.name)}</option>`).join('');
      $('folderSourceProject').value=source?.tags[0]?.id||'';
      if(!source)await browse();
    }catch(error){$('folderSourceError').textContent=error.message;}
  }
  $('folderSourceCancel').onclick=()=>{serial++;$('folderSourceDialog').close();};
  $('folderBrowseGo').onclick=()=>browse($('folderBrowsePath').value.trim());
  $('folderBrowsePath').onkeydown=event=>{if(event.key==='Enter'){event.preventDefault();void browse(event.target.value.trim());}};
  $('folderBrowseUp').onclick=()=>browse(parent);
  $('folderSelectCurrent').onclick=()=>{if(current){selected.set(current,selected.get(current)||'folder-'+crypto.randomUUID());renderSelected();}};
  $('folderBrowseList').onclick=event=>{const button=event.target.closest('[data-open-folder]');if(button)void browse(button.dataset.openFolder);};
  $('folderBrowseList').onchange=event=>{const input=event.target;if(!input.matches('[data-select-folder]'))return;const path=input.dataset.selectFolder;if(input.checked)selected.set(path,selected.get(path)||'folder-'+crypto.randomUUID());else selected.delete(path);renderSelected();};
  $('folderSelectedList').onclick=event=>{const button=event.target.closest('[data-remove-folder]');if(button){selected.delete(button.dataset.removeFolder);renderSelected();}};
  $('folderSourceForm').onsubmit=async event=>{
    event.preventDefault();if(busy||(!editing&&!selected.size))return;
    busy=true;renderSelected();$('folderSourceCancel').disabled=true;
    const project=$('folderSourceProject').value;
    const excludes=$('folderSourceExcludes').value.split('\n').map(s=>s.trim()).filter(Boolean);
    const entries=editing?[[editing.settings.root,editing.id]]:[...selected];
    let saved=0;
    try {
      for(const [root,id] of entries){
        const payload={id,source_type:'folder',label:editing?$('folderSourceLabel').value.trim():root.split(/[\\/]/).filter(Boolean).pop()||root,enabled:editing?$('folderSourceEnabled').checked:true,tag_ids:project?[project]:[],settings:{root,excludes,include_code:$('folderSourceIncludeCode').checked,analyze_documents:$('folderSourceAnalyzeDocuments').checked}};
        await api(editing?'/sources/'+encodeURIComponent(id):'/sources',{method:editing?'PUT':'POST',body:JSON.stringify(payload)});
        selected.delete(root);saved++;
      }
      $('folderSourceDialog').close();
    }catch(error){$('folderSourceError').textContent=error.message;}
    finally{
      busy=false;$('folderSourceCancel').disabled=false;renderSelected();
      if(saved){await Promise.all([loadSources(),loadTags()]);document.dispatchEvent(new CustomEvent('secretary:source-saved'));}
    }
  };
  window.FolderSources={open};
})();

(function(root) {
  async function openPluginFiles({id,request,tr,escapeText}) {
    const endpoint=`/plugin-files/${encodeURIComponent(id)}`;
    const dialog=document.createElement('dialog');
    dialog.className='plugin-files-dialog';
    dialog.setAttribute('aria-label',tr('Файлы и папки'));
    document.body.append(dialog);
    dialog.addEventListener('close',()=>dialog.remove(),{once:true});
    const e=escapeText;
    let files=[],nextOffset=null;
    const error=message=>{const p=dialog.querySelector('[data-error]');if(p)p.textContent=message;};
    const drawFiles=()=>{
      const list=dialog.querySelector('[data-files]');list.replaceChildren();
      for(const file of files) {
        const row=document.createElement('li');
        const link=document.createElement('a');link.textContent=file.filename;
        link.href=`/api/v1/files/${encodeURIComponent(file.id)}/download`;link.download=file.filename;
        row.append(link,document.createTextNode(` · ${Math.ceil(file.size_bytes/1024)} KB · ${tr(file.storage_kind==='temporary'?'Временная папка':'Папка пространства')} `));
        const remove=document.createElement('button');remove.type='button';remove.textContent=tr('Удалить');remove.className='danger';
        remove.addEventListener('click',async()=>{
          if(!confirm(tr('Удалить файл «{0}»?',file.filename)))return;
          remove.disabled=true;
          try {await request(`${endpoint}/${encodeURIComponent(file.id)}`,{method:'DELETE'});files=files.filter(f=>f.id!==file.id);drawFiles();}
          catch(err){error(err.message);remove.disabled=false;}
        });
        row.append(remove);list.append(row);
      }
      if(!files.length){const p=document.createElement('li');p.textContent=tr('Файлов пока нет');list.append(p);}
      dialog.querySelector('[data-more]').hidden=nextOffset===null;
    };
    async function load() {
      const data=await request(endpoint);
      if(!dialog.isConnected)return;
      files=data.items;nextOffset=data.next_offset;
      const granted=data.storage.project_ids||[],selected=data.storage.default_project_id||'';
      dialog.innerHTML=`<form class="plugin-files-form"><div class="dialog-heading"><h2>${e(tr('Файлы и папки'))}</h2><button type="button" data-close aria-label="${e(tr('Закрыть'))}">×</button></div>
        <p>${e(tr('Разрешите папки пространств для этого плагина. Новые файлы сохраняются в выбранную папку; существующие файлы не перемещаются.'))}</p>
        <label>${e(tr('Разрешённые папки пространств'))}<select name="projects" multiple size="5">${data.projects.map(p=>`<option value="${e(p.id)}" ${granted.includes(p.id)?'selected':''}>${e(p.path||p.name)}</option>`).join('')}</select></label>
        <label>${e(tr('Сохранять по умолчанию'))}<select name="destination"><option value="">${e(tr('Временная папка'))}</option>${data.projects.map(p=>`<option value="${e(p.id)}" ${selected===p.id?'selected':''}>${e(p.path||p.name)}</option>`).join('')}</select></label>
        <button type="submit">${e(tr('Сохранить'))}</button>
        <p>${e(tr('Временные файлы хранятся до удаления пользователем. Плагин получает доступ только к своим файлам в разрешённых папках.'))}</p>
        <label>${e(tr('Загрузить файл для плагина'))}<input type="file" accept=".docx,.xlsx,.pptx,.png,.jpg,.jpeg" data-upload></label>
        <p>DOCX · XLSX · PPTX · PNG · JPEG · ${e(tr('До 16 МиБ на файл'))}</p>
        <p class="error" role="alert" data-error></p><ul data-files></ul><button type="button" data-more>${e(tr('Показать ещё'))}</button>
      </form>`;
      dialog.querySelector('[data-close]').addEventListener('click',()=>dialog.close());
      dialog.querySelector('form').addEventListener('submit',async event=>{
        event.preventDefault();const button=dialog.querySelector('[type=submit]');button.disabled=true;error('');
        const projectIds=[...dialog.querySelector('[name=projects]').selectedOptions].map(o=>o.value);
        const defaultId=dialog.querySelector('[name=destination]').value;
        try {
          if(defaultId&&!projectIds.includes(defaultId))throw Error(tr('Сначала разрешите выбранную папку пространства'));
          await request(endpoint+'/storage',{method:'PUT',body:JSON.stringify({project_ids:projectIds,default_project_id:defaultId||null})});
          await load();
        } catch(err){error(err.message);button.disabled=false;}
      });
      for(const control of dialog.querySelectorAll('select'))control.addEventListener('change',()=>{dialog.querySelector('[data-upload]').disabled=true;});
      dialog.querySelector('[data-upload]').addEventListener('change',async event=>{
        const file=event.target.files[0];if(!file)return;event.target.disabled=true;error('');
        try {
          if(file.size>16*1024*1024)throw Error(tr('До 16 МиБ на файл'));
          await request(endpoint+'?filename='+encodeURIComponent(file.name),{method:'POST',headers:{'Content-Type':'application/octet-stream'},body:file});
          await load();
        } catch(err){error(err.message);event.target.disabled=false;}
      });
      dialog.querySelector('[data-more]').addEventListener('click',async event=>{
        event.target.disabled=true;
        try {const page=await request(endpoint+'?offset='+nextOffset);files.push(...page.items);nextOffset=page.next_offset;drawFiles();}
        catch(err){error(err.message);}finally{event.target.disabled=false;}
      });
      drawFiles();
    }
    dialog.innerHTML='<p role="status">'+e(tr('Загрузка…'))+'</p>';
    dialog.showModal();
    try {await load();}catch(err){dialog.close();throw err;}
    return dialog;
  }
  root.SecretaryPluginFiles={open:openPluginFiles};
  if(typeof module!=='undefined')module.exports={openPluginFiles};
})(globalThis);

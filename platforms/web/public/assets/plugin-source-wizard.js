let pluginSourceWizard = null;
let pluginUpgradeWizardQueue = [];

async function startPluginUpgradeWizards(ids) {
  pluginUpgradeWizardQueue = [...ids];
  await openNextPluginUpgradeWizard();
}

async function openNextPluginUpgradeWizard() {
  const id = pluginUpgradeWizardQueue.shift();
  if (id) await openPluginSourceWizard(id);
}

function pluginWizardApplies(item, values) {
  return !item.when || values[item.when.field] === item.when.equals;
}

function pluginWizardSteps(plugin, values) {
  const steps = plugin.configuration_steps?.length ? plugin.configuration_steps : [
    { id: "settings", label: tr("Настройки"), fields: (plugin.settings_fields || []).filter(field => !field.hidden).map(field => field.id) },
    ...(plugin.auth_flows || []).map(flow => ({ id: flow.id, label: flow.label, auth_flow: flow.id, when: flow.when })),
  ];
  return steps.filter(step => pluginWizardApplies(step, values));
}

function pluginWizardSsoAddressValid(value) {
  try {
    const url = new URL(value);
    return url.protocol === "https:" && url.hostname.includes(".") &&
      !url.username && !url.password && !url.search && !url.hash;
  } catch { return false; }
}

function pluginPATURL(plugin, baseAddress) {
  const path = plugin.package_id === "jira_resources"
    ? "/secure/ViewProfile.jspa?selectedTab=com.atlassian.pats.pats-plugin:jira-user-personal-access-tokens"
    : plugin.package_id === "confluence_resources"
      ? "/plugins/personalaccesstokens/usertokens.action"
      : plugin.package_id === "gitlab_resources"
        ? "/-/user_settings/personal_access_tokens?scopes=read_api" : "";
  if (!path) return "";
  try {
    const base = new URL(baseAddress);
    if (base.protocol !== "https:" || !base.hostname || base.username || base.password || base.search || base.hash) return "";
    return `${base.origin}${base.pathname.replace(/\/$/, "")}${path}`;
  } catch { return ""; }
}

async function openPluginSourceWizard(id, {defaultProject} = {}) {
  try {
    await request(`/plugins/${encodeURIComponent(id)}/configure:start`, { method: "POST" });
    await loadSources();
    const plugin = pluginsState.find(item => item.id === id && !item.is_template);
    if (!plugin) throw new Error(tr("Источник не найден"));
    const source = sourcesState.find(item => item.id === plugin.source_id);
    defaultProject ??= source?.tags?.length === 1 ? source.tags[0].id : "root";
    let channelCatalog = [];
    if (plugin.package_id === "mts_link_meetings" || plugin.settings_fields?.some(field => field.project_mapping || field.id === "tracking_scopes")) await loadTags();
    if (plugin.package_id === "mts_link_meetings") {
      try { channelCatalog = (await request(`/mts-link/plugins/${encodeURIComponent(id)}/channel-catalog`)).items || []; }
      catch { /* The first connection has not discovered channels yet. */ }
    }
    pluginSourceWizard = { id, defaultProject: tagsState.some(project => project.id === defaultProject) ? defaultProject : "root", index: 0, authChoices: [], authIdentity: "", authChoice: "", values: {
      ...(plugin.package_id === "mts_link_meetings" ? { base_url: "https://gw.mts-link.ru" } : {}),
      ...plugin.settings_values }, channelCatalog, catalogs: {}, channelCatalogRequested: false,
      channelCatalogLoading: false, channelCatalogReady: false, channelCatalogError: "", busy: false };
    renderPluginSourceWizard();
    $("pluginSourceWizardDialog").showModal();
  } catch (error) { toast(error.message, true); }
}

function capturePluginWizardFields() {
  if (!pluginSourceWizard) return;
  $("pluginSourceWizardFields").querySelectorAll("[name]").forEach(input => {
    pluginSourceWizard.values[input.name] = input.type === "checkbox" ? (input.checked ? "yes" : "no") : input.value;
  });
  $("pluginSourceWizardFields").querySelectorAll("[data-plugin-remote-search]").forEach(input => {
    const catalog=pluginSourceWizard.catalogs[input.dataset.pluginRemoteSearch] ||= {items:[],requested:false,loading:false,error:""};
    catalog.query=input.value;
  });
  if (pluginSourceWizard.trackingRows) {
    const rows=pluginSourceWizard.trackingRows;
    $("pluginSourceWizardFields").querySelectorAll("[data-scope-query]").forEach(input=>{const row=rows[Number(input.dataset.scopeQuery)];if(row && row.query!==input.value){row.query=input.value;row.id="";row.name="";}});
    $("pluginSourceWizardFields").querySelectorAll("[data-scope-project]").forEach(input=>{rows[Number(input.dataset.scopeProject)].project_id=input.value;});
    pluginSourceWizard.values.tracking_scopes=JSON.stringify(rows.map(({type,id,name,project_id})=>({type,id,name,project_id})));
  }
  const chatProjects = $("pluginSourceWizardFields").querySelector("[data-plugin-chat-projects]");
  if (chatProjects) pluginSourceWizard.values.chat_projects = JSON.stringify(Object.fromEntries(
    [...chatProjects.querySelectorAll("select[data-chat-id]")].filter(input => input.value).map(input => [input.dataset.chatId, input.value])));
  $("pluginSourceWizardFields").querySelectorAll("[data-plugin-status-table]").forEach(table => {
    pluginSourceWizard.values[table.dataset.pluginStatusTable] = JSON.stringify(
      [...table.querySelectorAll("[data-plugin-status-row]")].map(input => input.value));
  });
  $("pluginSourceWizardFields").querySelectorAll("[data-plugin-channel-catalog]").forEach(table => {
    pluginSourceWizard.values[table.dataset.pluginChannelCatalog] = JSON.stringify(
      [...table.querySelectorAll("input[type=checkbox]:checked")].map(input => input.value));
  });
  $("pluginSourceWizardFields").querySelectorAll("[data-plugin-setting-catalog]").forEach(table => {
    pluginSourceWizard.values[table.dataset.pluginSettingCatalog] = JSON.stringify(table.dataset.projectMapping ?
      Object.fromEntries([...table.querySelectorAll("select[data-external-id]")].filter(input=>input.value).map(input=>[input.dataset.externalId,input.value])) :
      [...table.querySelectorAll("input[type=checkbox]:checked")].map(input => input.value));
  });
}

function pluginWizardChatProjects(value) {
  try { const parsed = JSON.parse(value || "{}"); return parsed && typeof parsed === "object" && !Array.isArray(parsed) ? parsed : {}; }
  catch { return {}; }
}

function pluginWizardProjectMapping(value) {
 try { const parsed=JSON.parse(value || "{}"); return Array.isArray(parsed) ? Object.fromEntries(parsed.map(id=>[id,"root"])) : parsed || {}; }
 catch {return {};}
}

function pluginWizardStatusRows(value) {
  try {
    const rows = JSON.parse(value || "[]");
    return Array.isArray(rows) ? rows.filter(row => typeof row === "string") : [];
  } catch { return []; }
}

async function refreshPluginChannelCatalog() {
  const state = pluginSourceWizard;
  if (!state || state.channelCatalogLoading) return;
  capturePluginWizardFields();
  state.channelCatalogRequested = true;
  state.channelCatalogLoading = true;
  state.channelCatalogReady = false;
  state.channelCatalogError = "";
  renderPluginSourceWizard();
  try {
    const result = await request(`/mts-link/plugins/${encodeURIComponent(state.id)}/channel-catalog:refresh`,
      { method: "POST", body: "{}" });
    if (pluginSourceWizard !== state) return;
    state.channelCatalog = result.items || [];
    state.channelCatalogReady = true;
  } catch (error) {
    if (pluginSourceWizard !== state) return;
    state.channelCatalogError = error.message;
  } finally {
    if (pluginSourceWizard === state) {
      state.channelCatalogLoading = false;
      renderPluginSourceWizard();
    }
  }
}

async function refreshPluginSettingCatalog(fieldId) {
  const state = pluginSourceWizard;
  if (!state) return;
  const catalog = state.catalogs[fieldId] ||= { items: [], requested: false, loading: false, error: "" };
  const field=pluginsState.find(item=>item.id===state.id)?.settings_fields?.find(item=>item.id===fieldId);
  if(catalog.loading && !field?.catalog_search) return;
  capturePluginWizardFields();
  if(field?.catalog_search && !catalog.query?.trim()) return;
  catalog.controller?.abort();
  const controller=new AbortController();catalog.controller=controller;
  const query=catalog.query?.trim();
  catalog.requested = true;
  catalog.loading = true;
  catalog.error = "";
  renderPluginSourceWizard();
  try {
    const result = await request(`/plugins/${encodeURIComponent(state.id)}/settings/${encodeURIComponent(fieldId)}/catalog`,
      { method: "POST", body: JSON.stringify(field?.catalog_search ? {query} : {}), signal:controller.signal });
    if (pluginSourceWizard !== state || catalog.controller!==controller || field?.catalog_search && catalog.query?.trim()!==query) return;
    catalog.items = result.items || [];
    if(field?.catalog_search && !field.table && catalog.items.length===1 && /^(?:[1-9]\d*|https?:\/\/)/i.test(catalog.query.trim())) {
      state.values[fieldId]=catalog.items[0].id;catalog.selectedName=catalog.items[0].name;
    }
  } catch (error) {
    if (pluginSourceWizard !== state) return;
    if(catalog.controller!==controller) return;
    catalog.error = error.message;
  } finally {
    if (pluginSourceWizard === state && catalog.controller===controller) { catalog.loading = false; renderPluginSourceWizard(); }
  }
}

function pluginTrackingRows(state) {
 if (!state.trackingRows) {try {state.trackingRows=JSON.parse(state.values.tracking_scopes || "[]");}catch{state.trackingRows=[];}
  state.trackingRows=state.trackingRows.map(row=>({...row,query:row.name || row.id,project_id:row.project_id || "root"}));}
 return state.trackingRows;
}
async function findPluginTrackingScope(index) {
 capturePluginWizardFields();const state=pluginSourceWizard,row=state?.trackingRows?.[index];if(!row || !row.query?.trim() || row.loading)return;
 const query=row.query,type=row.type;row.loading=true;row.error="";row.matches=[];renderPluginSourceWizard();
 try {const result=await request(`/plugins/${encodeURIComponent(state.id)}/settings/tracking_scopes/catalog`,{method:"POST",body:JSON.stringify({query,scope_type:type})});
  if(pluginSourceWizard!==state || !state.trackingRows.includes(row) || row.query!==query || row.type!==type)return;
  row.matches=result.items || [];
  if(row.matches.length===1){row.id=row.matches[0].id;row.name=row.matches[0].name;row.query=row.name;row.matches=[];}
  else if(!row.matches.length)row.error=tr("Ничего не найдено");
 }catch(error){if(pluginSourceWizard===state)row.error=error.message;}
 finally{row.loading=false;if(pluginSourceWizard===state)renderPluginSourceWizard();}
}
function trackingScopesMarkup(state) {
 const rows=pluginTrackingRows(state);
 return `<div class="plugin-tracking-scopes"><div class="plugin-channel-list"><table><thead><tr><th>${tr("Тип")}</th><th>${tr("Страница или раздел Confluence")}</th><th>${tr("Пространство")}</th><th></th></tr></thead><tbody>${rows.map((row,index)=>`<tr><td><select data-scope-type="${index}" aria-label="${tr("Тип области")}"><option value="page" ${row.type==='page'?'selected':''}>${tr("Страница")}</option><option value="space" ${row.type==='space'?'selected':''}>${tr("Раздел")}</option></select></td><td><div class="actions"><input data-scope-query="${index}" value="${escapeAttr(row.query||'')}" aria-label="${tr("Название, ID или URL страницы")}" placeholder="${tr(row.type==='space'?'Ключ раздела Confluence':'Название, ID или URL страницы')}"><button type="button" data-scope-find="${index}" ${row.loading?'disabled':''}>${tr(row.loading?'Поиск…':'Найти')}</button></div>${row.error?`<p class="error" role="alert">${escapeText(row.error)}</p>`:''}${(row.matches||[]).map(item=>`<button type="button" data-scope-choose="${index}" data-value="${escapeAttr(item.id)}">${escapeText(item.name)}</button>`).join('')}</td><td><select data-scope-project="${index}" aria-label="${tr("Проект страницы")}"><option value="root" ${row.project_id==='root'?'selected':''}>${tr("Общее пространство")}</option>${tagsState.map(project=>`<option value="${escapeAttr(project.id)}" ${row.project_id===project.id?'selected':''}>${escapeText(project.path||project.name)}</option>`).join('')}</select></td><td><button type="button" data-scope-remove="${index}">${tr("Удалить")}</button></td></tr>`).join('')}</tbody></table></div><p class="hint">${tr("Страницы отслеживаются вместе с вложенными.")}</p><button type="button" data-scope-add>${tr("Добавить страницу или раздел")}</button></div>`;
}

function renderPluginSourceWizard() {
  const state = pluginSourceWizard;
  if (!state) return;
  const plugin = pluginsState.find(item => item.id === state.id);
  if (!plugin) { $("pluginSourceWizardDialog").close(); return; }
  const steps = pluginWizardSteps(plugin, state.values);
  state.index = Math.min(state.index, Math.max(0, steps.length - 1));
  const step = steps[state.index];
  $("pluginSourceWizardTitle").textContent = `${tr("Настройка подключения")} · ${plugin.label}`;
  $("pluginSourceWizardProgress").textContent = `${state.index + 1} / ${steps.length} · ${tr(step.label)}`;
  const fields = (plugin.settings_fields || []).filter(field => step.fields?.includes(field.id) && !field.hidden && pluginWizardApplies(field, state.values));
  const flow = plugin.auth_flows?.find(item => item.id === step.auth_flow);
  $("pluginSourceWizardFields").innerHTML = fields.map(field => {
    const value = state.values[field.id] || "";
    const saved = plugin.configured_fields?.includes(field.id);
    const required = field.required && !(field.secret && saved) ? "required" : "";
    let input;
    if (field.id === "tracking_scopes") {
      input=trackingScopesMarkup(state);
    } else if (plugin.package_id === "mts_link_meetings" && field.id === "chat_projects") {
      const selected = pluginWizardChatProjects(value);
      const personal = new Set(state.channelCatalog.filter(chat => chat.kind === "personal").map(chat => chat.id));
      const known = new Set(state.channelCatalog.map(chat => chat.id));
      const choices = [...state.channelCatalog.filter(chat => chat.kind !== "personal"), ...Object.keys(selected).filter(id => !known.has(id) && !personal.has(id)).map(id => ({id, name:id}))];
      input = `<div class="plugin-status-table" data-plugin-chat-projects>
        <button type="button" data-plugin-channel-refresh ${state.channelCatalogLoading ? "disabled" : ""}>${tr("Обновить список")}</button>
        ${state.channelCatalogLoading ? `<p class="hint">${tr("Загрузка списка…")}</p>` : ""}
        ${state.channelCatalogError ? `<p class="error">${escapeText(state.channelCatalogError)}</p>` : ""}
        ${choices.length ? `<input type="search" data-plugin-chat-search placeholder="${escapeAttr(tr("Поиск"))}">
          <div class="plugin-channel-list"><table><thead><tr><th>${tr("Чат")}</th><th>${tr("Пространство")}</th></tr></thead><tbody>${choices.map(chat => `<tr><td>${escapeText(chat.name)}</td><td><select data-chat-id="${escapeAttr(chat.id)}" aria-label="${escapeAttr(chat.name)}">
          <option value="">${tr("Не отслеживать")}</option><option value="root" ${selected[chat.id] === "root" ? "selected" : ""}>${tr("Общее пространство")}</option>${tagsState.map(project => `<option value="${escapeAttr(project.id)}" ${selected[chat.id] === project.id ? "selected" : ""}>${escapeText(project.path || project.name)}</option>`).join("")}
          </select></td></tr>`).join("")}</tbody></table></div>` : ""}
        <p class="hint">${tr("Для отслеживания чата выберите пространство.")}</p></div>`;
      if (!state.channelCatalogRequested) queueMicrotask(() => { if (pluginSourceWizard === state) void refreshPluginChannelCatalog(); });
    } else if(field.catalog_search && !field.table) {
      const catalog=state.catalogs[field.id] ||= {items:[],requested:false,loading:false,error:"",query:""};
      input=`<div class="plugin-status-table" data-plugin-lookup="${escapeAttr(field.id)}">
       <div class="actions"><input type="search" data-plugin-remote-search="${escapeAttr(field.id)}" aria-label="${escapeAttr(tr(field.catalog_placeholder||field.label))}" placeholder="${escapeAttr(tr(field.catalog_placeholder||field.label))}" value="${escapeAttr(catalog.query||'')}"><button type="button" data-plugin-catalog-refresh="${escapeAttr(field.id)}">${tr("Найти")}</button></div>
       <input name="${escapeAttr(field.id)}" value="${escapeAttr(value)}" type="hidden">
       ${value ? `<p data-plugin-selected-label>${escapeText(catalog.selectedName||tr('Выбрана страница'))} · ID ${escapeText(value)}</p>` : ''}
       ${catalog.loading ? `<p class="hint">${tr('Поиск…')}</p>` : ''}
       ${catalog.error ? `<p class="error" role="alert">${escapeText(catalog.error)}</p>` : ''}
       ${!catalog.loading && catalog.requested && !catalog.error && !catalog.items.length ? `<p>${tr('Ничего не найдено. Уточните название или вставьте ID/URL страницы.')}</p>` : ''}
       ${catalog.items.map(item=>`<button type="button" data-plugin-catalog-select="${escapeAttr(field.id)}" data-value="${escapeAttr(item.id)}">${escapeText(item.name)}</button>`).join('')}
      </div>`;
    } else if (field.table) {
      const mapping = field.project_mapping ? pluginWizardProjectMapping(value) : {};
      const rows = field.project_mapping ? Object.keys(mapping) : pluginWizardStatusRows(value);
      if (field.catalog_handler) {
        const catalog = state.catalogs[field.id] ||= { items: [], requested: false, loading: false, error: "" };
        const known = new Set(catalog.items.map(item => item.id));
        const choices = [...catalog.items, ...rows.filter(id => !known.has(id)).map(id => ({ id, name: id }))];
        input = `<div class="plugin-status-table" data-plugin-setting-catalog="${escapeAttr(field.id)}" ${field.project_mapping ? 'data-project-mapping="true"' : ""}>
          ${field.catalog_search ? `<input type="search" data-plugin-remote-search="${escapeAttr(field.id)}" aria-label="${escapeAttr(tr(field.catalog_placeholder||field.label))}" placeholder="${escapeAttr(tr(field.catalog_placeholder||field.label))}" value="${escapeAttr(catalog.query||'')}">` : ''}
          <button type="button" data-plugin-catalog-refresh="${escapeAttr(field.id)}" ${catalog.loading ? "disabled" : ""}>${tr(field.catalog_search ? "Найти" : "Обновить список")}</button>
          ${catalog.loading ? `<p class="hint">${tr("Загрузка списка…")}</p>` : ""}
          ${catalog.error ? `<p class="error">${escapeText(catalog.error)}</p>` : ""}
          ${choices.length ? `<input type="search" data-plugin-catalog-search placeholder="${escapeAttr(tr("Поиск"))}">
            <div class="plugin-channel-list"><table><thead><tr><th>${tr(field.project_mapping ? "Пространство" : "Выбрать")}</th><th>${escapeText(tr(field.label))}</th></tr></thead><tbody>${choices.map(item => `<tr><td>${field.project_mapping ? `<select data-external-id="${escapeAttr(item.id)}" aria-label="${escapeAttr(item.name)}"><option value="">${tr("Не отслеживать")}</option><option value="root" ${mapping[item.id]==="root"?"selected":""}>${tr("Общее пространство")}</option>${tagsState.map(project=>`<option value="${escapeAttr(project.id)}" ${mapping[item.id]===project.id?"selected":""}>${escapeText(project.path||project.name)}</option>`).join("")}</select>` : `<input type="checkbox" value="${escapeAttr(item.id)}" ${rows.includes(item.id) ? "checked" : ""} aria-label="${escapeAttr(item.name)}">`}</td><td>${escapeText(item.name)}</td></tr>`).join("")}</tbody></table></div>` : ""}</div>`;
        if (!field.catalog_search && !catalog.requested) queueMicrotask(() => { if (pluginSourceWizard === state) void refreshPluginSettingCatalog(field.id); });
      } else if (field.id === "channel_ids") {
        const known = new Set(state.channelCatalog.map(channel => channel.id));
        const choices = [...state.channelCatalog, ...rows.filter(id => !known.has(id)).map(id => ({ id, name: id }))];
        input = `<div class="plugin-status-table" data-plugin-channel-catalog="${escapeAttr(field.id)}">
          <button type="button" data-plugin-channel-refresh ${state.channelCatalogLoading ? "disabled" : ""}>${tr("Обновить список каналов")}</button>
          ${state.channelCatalogLoading ? `<p class="hint">${tr("Загрузка каналов МТС Линк…")}</p>` : ""}
          ${state.channelCatalogError ? `<p class="error">${escapeText(state.channelCatalogError)}</p>` : ""}
          ${!choices.length && state.channelCatalogReady ? `<p class="hint">${tr("Доступных каналов нет.")}</p>` : ""}
          ${choices.length ? `<input type="search" data-plugin-channel-search placeholder="${escapeAttr(tr("Поиск канала"))}" aria-label="${escapeAttr(tr("Поиск канала"))}">
            <div class="plugin-channel-list"><table><thead><tr><th>${tr("Выбрать")}</th><th>${tr("Канал")}</th></tr></thead><tbody>${choices.map(channel => `<tr><td><input type="checkbox" value="${escapeAttr(channel.id)}" ${rows.includes(channel.id) ? "checked" : ""} aria-label="${escapeAttr(channel.name)}"></td><td>${escapeText(channel.name)}</td></tr>`).join("")}</tbody></table></div>` : ""}
          <p class="hint">${tr("Пустой список не загружает сообщения каналов.")}</p></div>`;
        if (!state.channelCatalogRequested) queueMicrotask(() => { if (pluginSourceWizard === state) void refreshPluginChannelCatalog(); });
      } else {
        const label = tr("Статус Jira");
        input = `<div class="plugin-status-table" data-plugin-status-table="${escapeAttr(field.id)}"><table><thead><tr><th>${label}</th><th></th></tr></thead><tbody>${rows.map(row => `<tr><td><input data-plugin-status-row type="text" maxlength="100" value="${escapeAttr(row)}" aria-label="${label}"></td><td><button type="button" data-plugin-status-remove>${tr("Удалить")}</button></td></tr>`).join("")}</tbody></table><button type="button" data-plugin-status-add>${tr("Добавить статус")}</button><p class="hint">${tr("Пустой список не импортирует задачи из Jira.")}</p></div>`;
      }
    } else if (field.options?.length === 2 && field.options[0].value === "yes" && field.options[1].value === "no") {
      input = `<input name="${escapeAttr(field.id)}" type="checkbox" value="yes" ${value !== "no" ? "checked" : ""}>`;
    } else if (field.options?.length) {
      input = `<select name="${escapeAttr(field.id)}" ${required}><option value="">${tr("Выберите вариант")}</option>${field.options.map(option => `<option value="${escapeAttr(option.value)}" ${value === option.value ? "selected" : ""}>${escapeText(tr(option.label))}</option>`).join("")}</select>`;
    } else if (field.multiline) {
      input = `<textarea name="${escapeAttr(field.id)}" rows="4" ${required}>${escapeText(value)}</textarea>`;
    } else {
      input = `<input name="${escapeAttr(field.id)}" type="${field.secret ? "password" : field.integer_max ? "number" : "text"}" ${field.integer_max ? `min="${field.integer_min || 0}" max="${field.integer_max}" step="1"` : ""} value="${escapeAttr(value)}" ${required} autocomplete="off" ${field.secret && saved ? `placeholder="${escapeAttr(tr("Ключ сохранён · введите новый для замены"))}"` : ""}>`;
    }
    const patField = plugin.package_id === "gitlab_resources" && field.id === "api_token" ||
      state.values.auth_type === "pat" &&
      (plugin.package_id === "jira_resources" && field.id === "api_token" ||
        plugin.package_id === "confluence_resources" && field.id === "personal_token");
    const patURL = patField ? pluginPATURL(plugin, state.values.base_url) : "";
    const link = patURL ? `<p class="hint"><a href="${escapeAttr(patURL)}" target="_blank" rel="noopener noreferrer">${tr("Создать персональный токен")}</a></p>` : "";
    if (field.id === "tracking_scopes") return input;
    if (field.table || field.catalog_search || field.id === "chat_projects") return `<div class="plugin-status-field"><strong>${escapeText(tr(field.label))}</strong>${input}</div>`;
    if (field.options?.length === 2 && field.options[0].value === "yes" && field.options[1].value === "no")
      return `<div><label class="plugin-checkbox-label">${input}<span>${escapeText(tr(field.label))}</span></label></div>`;
    return `<div><label>${escapeText(tr(field.label))}${input}</label>${link}</div>`;
  }).join("") + (step.auth_flow ? `<p data-plugin-auth-status>${plugin.auth_configured ? tr("Вход в источник выполнен") : tr("Для работы источника выполните вход")}</p>` + (pluginAuthAvailable && flow
    ? flow.handler
      ? `<label>${escapeText(tr(flow.identity_label))}<input type="email" data-plugin-auth-identity value="${escapeAttr(state.authIdentity)}" autocomplete="off"></label>
        <button type="button" data-plugin-auth-discover>${tr("Найти организацию")}</button>
        ${state.authChoices.length ? `<label>${tr("Организация")}<select data-plugin-auth-choice>${state.authChoices.map(choice => `<option value="${escapeAttr(choice.id)}" ${choice.id === state.authChoice ? "selected" : ""}>${escapeText(choice.label)}</option>`).join("")}</select></label><button type="button" data-plugin-auth-prepare>${escapeText(flow.label)}</button>` : ""}`
      : `<button type="button" data-plugin-action="plugin-auth" data-id="${escapeAttr(state.id)}" data-flow-id="${escapeAttr(flow.id)}">${escapeText(flow.label)}</button>`
    : plugin.auth_configured ? "" : `<p>${tr(flow ? "Для SSO откройте настройки в настольном приложении macOS или Windows." :
      "Сценарий SSO недоступен. Проверьте HTTPS-адрес источника на первом шаге.")}</p>`) : "");
  $("pluginSourceWizardBack").hidden = state.index === 0;
  $("pluginSourceWizardNext").textContent = state.index === steps.length - 1 ? tr("Сохранить настройки") : tr("Далее");
  // The bridge is needed to perform a new login, not to reuse credentials
  // already confirmed by the server while editing an existing source.
  $("pluginSourceWizardNext").disabled = Boolean(step.auth_flow && !plugin.auth_configured);
  $("pluginSourceWizardError").hidden = true;
  if (state.busy) $("pluginSourceWizardDialog").querySelectorAll("button").forEach(button => { button.disabled = true; });
}

function setPluginSourceWizardBusy(state, busy) {
  if (pluginSourceWizard !== state) return;
  state.busy = busy;
  if (busy) {
    $("pluginSourceWizardDialog").querySelectorAll("button").forEach(button => { button.disabled = true; });
    return;
  }
  const error = $("pluginSourceWizardError");
  const message = error.hidden ? "" : error.textContent;
  $("pluginSourceWizardDialog").querySelectorAll("button").forEach(button => { button.disabled = false; });
  renderPluginSourceWizard();
  if (message) { error.textContent = message; error.hidden = false; }
}

$("pluginSourceWizardFields").addEventListener("click", event => {
  if (pluginSourceWizard?.busy) return;
  const scopeButton=event.target.closest("[data-scope-add],[data-scope-remove],[data-scope-find],[data-scope-choose]");
  if(scopeButton && pluginSourceWizard){
   capturePluginWizardFields();const rows=pluginTrackingRows(pluginSourceWizard);
   if(scopeButton.hasAttribute("data-scope-add"))rows.push({type:"page",id:"",name:"",query:"",project_id:pluginSourceWizard.defaultProject});
   else if(scopeButton.hasAttribute("data-scope-remove"))rows.splice(Number(scopeButton.dataset.scopeRemove),1);
   else if(scopeButton.hasAttribute("data-scope-find")){void findPluginTrackingScope(Number(scopeButton.dataset.scopeFind));return;}
   else {const row=rows[Number(scopeButton.dataset.scopeChoose)],item=row.matches.find(item=>item.id===scopeButton.dataset.value);if(item){row.id=item.id;row.name=item.name;row.query=item.name;row.matches=[];}}
   renderPluginSourceWizard();return;
  }
  if (event.target.closest("[data-plugin-channel-refresh]")) {
    void refreshPluginChannelCatalog();
    return;
  }
  const selection=event.target.closest("[data-plugin-catalog-select]");
  if(selection && pluginSourceWizard) {
    capturePluginWizardFields();
    const id=selection.dataset.pluginCatalogSelect,catalog=pluginSourceWizard.catalogs[id];
    pluginSourceWizard.values[id]=selection.dataset.value;
    catalog.selectedName=catalog.items.find(item=>item.id===selection.dataset.value)?.name;
    renderPluginSourceWizard();return;
  }
  const catalogRefresh = event.target.closest("[data-plugin-catalog-refresh]");
  if (catalogRefresh) { void refreshPluginSettingCatalog(catalogRefresh.dataset.pluginCatalogRefresh); return; }
  if (event.target.closest("[data-plugin-auth-discover], [data-plugin-auth-prepare]")) {
    void pluginWizardAuthAction(Boolean(event.target.closest("[data-plugin-auth-prepare]")));
    return;
  }
  const table = event.target.closest("[data-plugin-status-table]");
  if (table && (event.target.closest("[data-plugin-status-add]") || event.target.closest("[data-plugin-status-remove]"))) {
    capturePluginWizardFields();
    const name = table.dataset.pluginStatusTable;
    const rows = pluginWizardStatusRows(pluginSourceWizard.values[name]);
    if (event.target.closest("[data-plugin-status-add]") && rows.length < 50) rows.push("");
    else if (event.target.closest("[data-plugin-status-remove]")) {
      const index = [...table.querySelectorAll("[data-plugin-status-remove]")].indexOf(event.target.closest("[data-plugin-status-remove]"));
      rows.splice(index, 1);
    }
    pluginSourceWizard.values[name] = JSON.stringify(rows);
    renderPluginSourceWizard();
    return;
  }
  pluginAction(event);
});

async function pluginWizardAuthAction(prepare) {
  const state = pluginSourceWizard;
  if (!state || state.busy || !pluginAuthAvailable) return;
  const plugin = pluginsState.find(item => item.id === state.id);
  const step = pluginWizardSteps(plugin, state.values)[state.index];
  const flow = plugin.auth_flows?.find(item => item.id === step.auth_flow);
  if (!flow?.handler) return;
  const identity = $("pluginSourceWizardFields").querySelector("[data-plugin-auth-identity]")?.value.trim() || "";
  const changedIdentity = identity !== state.authIdentity;
  if (changedIdentity) { state.authChoices = []; state.authChoice = ""; }
  state.authIdentity = identity;
  if (!identity || !identity.includes("@")) {
    $("pluginSourceWizardError").textContent = tr("Укажите рабочий email.");
    $("pluginSourceWizardError").hidden = false;
    return;
  }
  if (prepare && changedIdentity) {
    renderPluginSourceWizard();
    $("pluginSourceWizardError").textContent = tr("Найдите организацию для нового email.");
    $("pluginSourceWizardError").hidden = false;
    return;
  }
  setPluginSourceWizardBusy(state, true);
  try {
    const path = `/plugin-auth/${encodeURIComponent(state.id)}/${encodeURIComponent(flow.id)}`;
    if (!prepare) {
      const result = await request(`${path}/discover`, { method: "POST", body: JSON.stringify({ identity }) });
      state.authChoices = result.choices || [];
      state.authChoice = state.authChoices[0]?.id || "";
      if (!state.authChoices.length) throw new Error(tr("Для этого email не найдены способы SSO."));
      renderPluginSourceWizard();
      return;
    }
    state.authChoice = $("pluginSourceWizardFields").querySelector("[data-plugin-auth-choice]")?.value || "";
    if (!state.authChoice) throw new Error(tr("Выберите организацию."));
    const result = await request(`${path}/prepare`, { method: "POST",
      body: JSON.stringify({ identity, choice: state.authChoice }) });
    pluginAuthRequestId = crypto.randomUUID();
    state.authPending = true;
    window.postMessage({ channel: "improver-plugin-auth-v1", from: "admin", action: "start",
      flowId: pluginAuthRequestId, pluginId: state.id, authFlowId: flow.id,
      authorizationUrl: result.authorization_url, ticket: result.ticket }, location.origin);
  } catch (error) {
    $("pluginSourceWizardError").textContent = error.message;
    $("pluginSourceWizardError").hidden = false;
  } finally { if (!state.authPending) setPluginSourceWizardBusy(state, false); }
}
$("pluginSourceWizardFields").addEventListener("change", event => {
  if (event.target.tagName !== "SELECT" || !pluginSourceWizard) return;
  capturePluginWizardFields();
  if(event.target.hasAttribute("data-scope-type")){const row=pluginSourceWizard.trackingRows[Number(event.target.dataset.scopeType)];row.type=event.target.value;row.id="";row.name="";row.query="";row.matches=[];row.error="";}
  const plugin = pluginsState.find(item => item.id === pluginSourceWizard.id);
  // A change of authentication must not carry a previously typed secret forward.
  if (event.target.name === "auth_type")
    for (const field of plugin.settings_fields || []) if (field.secret) delete pluginSourceWizard.values[field.id];
  renderPluginSourceWizard();
});
$("pluginSourceWizardFields").addEventListener("input", event => {
  if(event.target.matches("[data-plugin-remote-search]") && pluginSourceWizard) {
    const id=event.target.dataset.pluginRemoteSearch,catalog=pluginSourceWizard.catalogs[id];
    catalog.query=event.target.value;
    const field=pluginsState.find(item=>item.id===pluginSourceWizard.id)?.settings_fields?.find(field=>field.id===id);
    if(field && !field.table) {
      pluginSourceWizard.values[id]='';
      const container=event.target.closest('[data-plugin-lookup]');
      const selected=container.querySelector('[name]');if(selected)selected.value='';
      const label=container.querySelector('[data-plugin-selected-label]');if(label)label.hidden=true;
    }
    return;
  }
  if (!event.target.matches("[data-plugin-channel-search], [data-plugin-catalog-search], [data-plugin-chat-search]")) return;
  const query = event.target.value.trim().toLocaleLowerCase();
  event.target.closest("[data-plugin-channel-catalog], [data-plugin-setting-catalog], [data-plugin-chat-projects]").querySelectorAll("tbody tr").forEach(row => {
    row.hidden = !row.textContent.toLocaleLowerCase().includes(query);
  });
});
$("pluginSourceWizardFields").addEventListener("keydown",event=>{
 if(event.key==='Enter' && event.target.matches('[data-scope-query]')){event.preventDefault();void findPluginTrackingScope(Number(event.target.dataset.scopeQuery));return;}
 if(event.key==='Enter' && event.target.matches('[data-plugin-remote-search]')) {event.preventDefault();void refreshPluginSettingCatalog(event.target.dataset.pluginRemoteSearch);}
});
$("pluginSourceWizardBack").addEventListener("click", () => {
  if (!pluginSourceWizard || pluginSourceWizard.busy) return;
  capturePluginWizardFields();
  pluginSourceWizard.index = Math.max(0, pluginSourceWizard.index - 1);
  renderPluginSourceWizard();
});
$("pluginSourceWizardClose").addEventListener("click", () => {
  if (!pluginSourceWizard?.busy && !pluginAuthRequestId) $("pluginSourceWizardDialog").close();
});
$("pluginSourceWizardDialog").addEventListener("cancel", event => {
  if (pluginSourceWizard?.busy || pluginAuthRequestId) event.preventDefault();
});
$("pluginSourceWizardDialog").addEventListener("close", () => {
  for(const catalog of Object.values(pluginSourceWizard?.catalogs||{}))catalog.controller?.abort();
  pluginSourceWizard = null;
  $("pluginSourceWizardFields").replaceChildren();
  if (pluginUpgradeWizardQueue.length) queueMicrotask(openNextPluginUpgradeWizard);
});
$("pluginSourceWizardForm").addEventListener("submit", async event => {
  event.preventDefault();
  const state = pluginSourceWizard;
  if (!state || state.busy || !event.currentTarget.reportValidity()) return;
  capturePluginWizardFields();
  const plugin = pluginsState.find(item => item.id === state.id);
  const step = pluginWizardSteps(plugin, state.values)[state.index];
  if(step.fields?.includes("tracking_scopes") && pluginTrackingRows(state).some(row=>!row.id || row.loading)) {
    $("pluginSourceWizardError").textContent=tr("Найдите и выберите каждую страницу или раздел Confluence.");$("pluginSourceWizardError").hidden=false;return;
  }
  if (step.fields?.includes("channel_ids") &&
      pluginWizardStatusRows(state.values.channel_ids).length > 0 && !state.channelCatalogReady) {
    $("pluginSourceWizardError").textContent = tr("Не удалось загрузить список каналов МТС Линк. Повторите запрос.");
    $("pluginSourceWizardError").hidden = false;
    return;
  }
  if (step.fields?.includes("chat_projects")) {
    const selected = pluginWizardChatProjects(state.values.chat_projects);
    if (Object.keys(selected).length > 50 || Object.keys(selected).length && !state.channelCatalogReady) {
      $("pluginSourceWizardError").textContent = tr("Обновите список и выберите пространства не более чем для 50 чатов.");
      $("pluginSourceWizardError").hidden = false;
      return;
    }
  }
  for (const field of plugin.settings_fields || []) {
    if (!pluginWizardApplies(field,state.values) || !step.fields?.includes(field.id)) continue;
    if(field.catalog_search && !field.table && field.required && !state.values[field.id]?.trim()) {
      $("pluginSourceWizardError").textContent=tr("Найдите и выберите страницу Confluence по названию, ID или URL.");$("pluginSourceWizardError").hidden=false;return;
    }
    if (!field.table) continue;
    if (field.project_mapping) {
      const mapping=pluginWizardProjectMapping(state.values[field.id]);
      if(field.id!=="project_mappings" && Object.keys(mapping).length>500) { $("pluginSourceWizardError").textContent=tr("Выбрано более 500 проектов GitLab"); $("pluginSourceWizardError").hidden=false; return; }
      state.values[field.id]=JSON.stringify(mapping);
      continue;
    }
    const rows = pluginWizardStatusRows(state.values[field.id]).map(row => row.trim()).filter(Boolean);
    if (rows.length > (field.catalog_handler ? 500 : 50) || new Set(rows.map(row => row.toLocaleLowerCase())).size !== rows.length) {
      $("pluginSourceWizardError").textContent = field.id === "channel_ids" ?
        tr("Каналы должны быть уникальными; максимум 50 строк.") : tr("Статусы должны быть уникальными; максимум 50 строк.");
      $("pluginSourceWizardError").hidden = false;
      return;
    }
    state.values[field.id] = JSON.stringify(rows);
    if (field.catalog_handler && field.required && !rows.length) {
      $("pluginSourceWizardError").textContent = tr("Выберите хотя бы одно значение для поля «{0}».", tr(field.label));
      $("pluginSourceWizardError").hidden = false;
      return;
    }
  }
  if (plugin.package_id === "gitlab_resources" && step.id === "projects" &&
      !Object.keys(pluginWizardProjectMapping(state.values.project_ids)).length &&
      !Object.keys(pluginWizardProjectMapping(state.values.group_ids)).length) {
    $("pluginSourceWizardError").textContent = tr("Выберите хотя бы один проект или группу.");
    $("pluginSourceWizardError").hidden = false;
    return;
  }
  if (step.fields?.includes("base_url") && state.values.auth_type === "sso" &&
      !pluginWizardSsoAddressValid(state.values.base_url)) {
    $("pluginSourceWizardError").textContent = tr("Укажите полный HTTPS-адрес источника, например https://wiki.example.test.");
    $("pluginSourceWizardError").hidden = false;
    return;
  }
  setPluginSourceWizardBusy(state, true);
  try {
    if (step.auth_flow && !plugin.auth_configured) throw new Error(tr("Для работы плагина выполните вход"));
    const values = Object.fromEntries((step.fields || []).filter(id => pluginWizardApplies((plugin.settings_fields||[]).find(field=>field.id===id)||{},state.values) && state.values[id]?.trim()).map(id => [id, state.values[id]]));
    if (Object.keys(values).length) {
      await request(`/plugins/${encodeURIComponent(state.id)}/settings`, { method: "PUT", body: JSON.stringify({ values }) });
    }
    // Do not keep submitted secrets in the DOM or in wizard state.
    for (const field of plugin.settings_fields || []) if (field.secret) delete state.values[field.id];
    await loadSources();
    const updated = pluginsState.find(item => item.id === state.id);
    state.values = { ...updated.settings_values, ...state.values };
    if (state.index === pluginWizardSteps(updated, state.values).length - 1) {
      await request(`/plugins/${encodeURIComponent(state.id)}/configure:complete`, { method: "POST" });
      $("pluginSourceWizardDialog").close();
      await loadSources();
      document.dispatchEvent(new CustomEvent("secretary:source-saved", { detail: { sourceId: updated.source_id } }));
      toast(tr("Настройки сохранены"));
    } else {
      state.index++;
      renderPluginSourceWizard();
    }
  } catch (error) {
    $("pluginSourceWizardError").textContent = error.message;
    $("pluginSourceWizardError").hidden = false;
  } finally { setPluginSourceWizardBusy(state, false); }
});

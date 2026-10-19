var tr = globalThis.SecretaryI18n?.t || ((s, ...a) => s.replace(/\{(\d+)\}/g, (m, i) => i < a.length ? String(a[i]) : m));
const $ = (id) => document.getElementById(id);
let settingsState = null;
let sourcesState = [];
let pluginsState = [];
let pluginAuthAvailable = false;
let pluginAuthRequestId = null;
let tagsState = [];
let editingSourceId = null;
let signatureImages = [];
function populateTimezones(selected) {
  const select = $("timezone");
  if (!select.dataset.loaded) {
    const preferred = ["UTC", "Europe/Kaliningrad", "Europe/Moscow", "Europe/Samara", "Asia/Yekaterinburg", "Asia/Omsk", "Asia/Novosibirsk", "Asia/Krasnoyarsk", "Asia/Irkutsk", "Asia/Yakutsk", "Asia/Vladivostok", "Asia/Magadan", "Asia/Kamchatka"];
    const supported = typeof Intl.supportedValuesOf === "function" ? Intl.supportedValuesOf("timeZone") : [];
    const zones = [...new Set([...preferred, ...supported])];
    select.replaceChildren(...zones.map(zone => {
      const option = document.createElement("option");
      option.value = zone;
      option.textContent = zone.replaceAll("_", " ");
      return option;
    }));
    select.dataset.loaded = "true";
  }
  if (selected && ![...select.options].some(option => option.value === selected)) {
    const option = document.createElement("option");
    option.value = selected;
    option.textContent = selected;
    select.append(option);
  }
  select.value = selected || "Europe/Moscow";
}

function signatureImageNode(image) {
  const node = document.createElement("img");
  node.dataset.signatureImage = image.id;
  node.src = `data:${image.content_type};base64,${image.data}`;
  node.alt = tr("Изображение в подписи");
  node.contentEditable = "false";
  return node;
}

function renderSignature(signature) {
  const editor = $("meetingSignature");
  editor.replaceChildren();
  const parts = signature.split(/(\[\[image:[A-Za-z0-9_-]{1,64}\]\])/g);
  for (const part of parts) {
    const id = /^\[\[image:([A-Za-z0-9_-]{1,64})\]\]$/.exec(part)?.[1];
    const image = signatureImages.find(item => item.id === id);
    if (image) editor.append(signatureImageNode(image));
    else if (part) editor.append(document.createTextNode(part));
  }
}

function signatureText() {
  const read = node => {
    if (node.nodeType === 3) return node.textContent;
    if (node.nodeType !== 1) return "";
    if (node.dataset.pendingSignatureImage) return "";
    if (node.tagName === "IMG") return node.dataset.signatureImage ? `[[image:${node.dataset.signatureImage}]]` : "";
    if (node.tagName === "BR") return "\n";
    const content = [...node.childNodes].map(read).join("");
    return node.tagName === "DIV" || node.tagName === "P" ? content + (node.nextSibling ? "\n" : "") : content;
  };
  return [...$("meetingSignature").childNodes].map(read).join("").replaceAll("\u00a0", " ");
}

function insertSignatureNode(node, range) {
  const editor = $("meetingSignature");
  if (!range || !editor.contains(range.commonAncestorContainer)) {
    editor.append(node);
    return;
  }
  const last = node.nodeType === 11 ? node.lastChild : node;
  range.deleteContents();
  range.insertNode(node);
  if (last) range.setStartAfter(last);
  range.collapse(true);
  const selection = window.getSelection();
  selection.removeAllRanges();
  selection.addRange(range);
}

async function signatureClipboardImage(file) {
  if (!file || !["image/png", "image/jpeg", "image/gif"].includes(file.type) || file.size > 256 * 1024) throw Error(tr("Вставьте PNG, JPEG или GIF до 256 КБ; не более пяти изображений"));
  const dataURL = await new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result);
    reader.onerror = () => reject(Error(tr("Не удалось прочитать изображение")));
    reader.readAsDataURL(file);
  });
  return {content_type: file.type, data: String(dataURL).split(",", 2)[1]};
}

function signatureDataImage(source) {
  const match = /^data:(image\/(?:png|jpeg|gif));base64,([A-Za-z0-9+/=\s]+)$/i.exec(source || "");
  if (!match) return null;
  const data = match[2].replace(/\s/g, "");
  if (data.length > 350000) throw Error(tr("Вставьте PNG, JPEG или GIF до 256 КБ; не более пяти изображений"));
  return {content_type: match[1].toLowerCase(), data};
}

async function signaturePasteFragment(clipboard) {
  const html = clipboard.getData("text/html");
  const imageFiles = [...(clipboard.files || []), ...[...(clipboard.items || [])].filter(item => item.kind === "file").map(item => item.getAsFile())]
    .filter((file, index, files) => file && file.type.startsWith("image/") && files.indexOf(file) === index);
  const fragment = document.createDocumentFragment();
  const pending = [];
  if (!html) {
    if (imageFiles[0]) {
      const image = await signatureClipboardImage(imageFiles[0]);
      image.id = `image_${Date.now()}_${Math.random().toString(36).slice(2, 10)}`;
      signatureImages.push(image);
      fragment.append(signatureImageNode(image));
    } else {
      fragment.append(document.createTextNode(clipboard.getData("text/plain") || ""));
    }
    return {fragment, pending};
  }
  const template = document.createElement("template");
  template.innerHTML = html;
  const standardImages = template.content.querySelectorAll("img").length > 0;
  let fileIndex = 0;
  const append = async node => {
    if (node.nodeType === 3) {
      fragment.append(document.createTextNode(node.textContent));
      return;
    }
    if (node.nodeType !== 1 || ["STYLE", "SCRIPT", "META", "HEAD", "TITLE"].includes(node.tagName)) return;
    if (node.tagName === "BR") {
      fragment.append(document.createTextNode("\n"));
      return;
    }
    if (node.tagName === "IMG" || (!standardImages && node.tagName.toUpperCase() === "V:IMAGEDATA")) {
      let image = signatureDataImage(node.getAttribute("src"));
      if (!image && imageFiles[fileIndex]) image = await signatureClipboardImage(imageFiles[fileIndex++]);
      if (image) {
        if (signatureImages.length >= 5) throw Error(tr("Вставьте PNG, JPEG или GIF до 256 КБ; не более пяти изображений"));
        image.id = `image_${Date.now()}_${Math.random().toString(36).slice(2, 10)}`;
        signatureImages.push(image);
        fragment.append(signatureImageNode(image));
      } else {
        const placeholder = document.createElement("span");
        placeholder.className = "signature-image-pending";
        placeholder.dataset.pendingSignatureImage = "true";
        placeholder.contentEditable = "false";
        placeholder.textContent = tr("Поиск изображения Outlook…");
        pending.push({node: placeholder, width: Number(node.getAttribute("width")) || 0, height: Number(node.getAttribute("height")) || 0});
        fragment.append(placeholder);
      }
      return;
    }
    for (const child of node.childNodes) await append(child);
    if (["DIV", "P", "TR", "LI"].includes(node.tagName) && node.nextSibling) fragment.append(document.createTextNode("\n"));
  };
  for (const node of template.content.childNodes) await append(node);
  return {fragment, pending};
}

function useSignatureCandidate(pending, candidate) {
  if (signatureImages.length >= 5) {
    toast(tr("Вставьте PNG, JPEG или GIF до 256 КБ; не более пяти изображений"), true);
    return false;
  }
  const image = {id: `image_${Date.now()}_${Math.random().toString(36).slice(2, 10)}`, content_type: candidate.content_type, data: candidate.data};
  signatureImages.push(image);
  pending.node.replaceWith(signatureImageNode(image));
  return true;
}

async function restoreOutlookSignatureImages(pending) {
  const candidates = await request("/signature-image-candidates");
  if (!Array.isArray(candidates) || candidates.length === 0) {
    $("signatureCandidates").hidden = true;
    for (const item of pending) item.node.textContent = tr("Изображение Outlook недоступно — вставьте его отдельно");
    toast(tr("Outlook не передал данные изображения. Скопируйте саму картинку и вставьте её отдельно."), true);
    return;
  }
  const unresolved = [];
  for (const item of pending) {
    const matching = item.width && item.height ? candidates.filter(candidate =>
      Math.abs(Math.log((candidate.width / candidate.height) / (item.width / item.height))) < 0.15) : [];
    const ranked = matching.length ? matching : candidates;
    const compatible = !item.width || !item.height || matching.length > 0;
    if (compatible && signatureImages.length < 5 && Number(ranked[0].uses) >= 3 && (!ranked[1] || Number(ranked[0].uses) >= 3 * Number(ranked[1].uses))) {
      useSignatureCandidate(item, ranked[0]);
      toast(tr("Изображение подписи восстановлено из отправленных писем"));
      continue;
    }
    item.node.textContent = tr("Выберите изображение подписи ниже");
    unresolved.push({item, ranked});
  }
  const list = $("signatureCandidates");
  const showChoices = () => {
    list.replaceChildren();
    if (!unresolved.length) {
      list.hidden = true;
      return;
    }
    const {item, ranked} = unresolved[0];
    for (const [index, candidate] of ranked.entries()) {
      const button = document.createElement("button");
      button.type = "button";
      const preview = document.createElement("img");
      preview.src = `data:${candidate.content_type};base64,${candidate.data}`;
      preview.alt = tr("Изображение {0}", index + 1);
      const label = document.createElement("span");
      label.textContent = tr("Вариант {0}", index + 1);
      button.append(preview, label);
      button.onclick = () => {
        if (useSignatureCandidate(item, candidate)) {
          unresolved.shift();
          showChoices();
        }
      };
      list.append(button);
    }
    list.hidden = false;
  };
  showChoices();
}

$("meetingSignature").addEventListener("paste", async event => {
  if (!event.clipboardData) return;
  const range = window.getSelection()?.rangeCount ? window.getSelection().getRangeAt(0).cloneRange() : null;
  event.preventDefault();
  $("signatureCandidates").hidden = true;
  try {
    signatureImages = signatureImages.filter(image => signatureText().includes(`[[image:${image.id}]]`));
    const {fragment, pending} = await signaturePasteFragment(event.clipboardData);
    insertSignatureNode(fragment, range);
    if (pending.length) await restoreOutlookSignatureImages(pending);
  } catch (error) {
    toast(error.message, true);
  }
});

function addEmployeeRow(id, person = {name: "", emails: []}) {
  const row = document.createElement("tr");
  for (const [key, label, value] of [["name", "Имя", person.name], ["emails", "Email", person.emails.join(", ")]]) {
    const cell = row.insertCell();
    const input = document.createElement("input");
    input.dataset.employeeField = key;
    input.setAttribute("aria-label", tr(label));
    input.required = true;
    input.value = value;
    if (key === "name") input.maxLength = 200;
    else { input.type = "email"; input.multiple = true; input.placeholder = tr("Email через запятую"); }
    cell.append(input);
  }
  const remove = document.createElement("button");
  remove.type = "button";
  remove.textContent = tr("Удалить");
  remove.onclick = () => row.remove();
  row.insertCell().append(remove);
  $(id).append(row);
  return row;
}
function readEmployees(id) {
  const seen = new Set();
  const rows = [...$(id).rows];
  if (rows.length > 200) throw Error(tr("Не более 200 сотрудников в списке"));
  return rows.map(row => {
    const name = row.querySelector('[data-employee-field="name"]').value.trim();
    const emailInput = row.querySelector('[data-employee-field="emails"]');
    const emails = emailInput.value.split(",").map(v => v.trim().toLowerCase());
    if (!name) throw Error(tr("Укажите имя сотрудника"));
    if (!emailInput.checkValidity() || emails.length > 20 || new Set(emails).size !== emails.length || emails.some(email => !email || seen.has(email))) throw Error(tr("Укажите корректные email без повторов"));
    emails.forEach(email => seen.add(email));
    return {name, emails};
  });
}
document.querySelectorAll("[data-add-employee]").forEach(button => {
  button.onclick = () => addEmployeeRow(button.dataset.addEmployee).querySelector("input").focus();
});

async function request(path, options = {}) {
  const response = await fetch(`/api/v1/admin${path}`, {
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
    ...options,
  });
  if (!response.ok) {
    const body = await response.json().catch(() => ({}));
    const detail = Array.isArray(body.detail)
      ? body.detail.map((item) => item.msg || String(item)).join("; ")
      : body.detail;
    const error = new Error(detail || tr("Ошибка {0}", response.status));
    error.status = response.status;
    throw error;
  }
  return response.status === 204 ? null : response.json();
}

function toast(message, error = false) {
  const node = $("toast");
  node.textContent = message;
  node.classList.toggle("error", error);
  node.classList.add("show");
  setTimeout(() => node.classList.remove("show"), 3200);
}

function setSourceFormError(message = "") {
  const node = $("sourceFormError");
  node.textContent = message;
  node.hidden = !message;
  if (message) {
    node.focus({ preventScroll: true });
    node.scrollIntoView({ block: "nearest" });
  }
}

const csv = (value) => (value || "").split(",").map((item) => item.trim()).filter(Boolean);
const listValues = (value) => (value || "").split(/[\n,]/).map((item) => item.trim()).filter(Boolean);
const setValue = (id, value) => { $(id).value = value ?? ""; };

const compatibleModelProvider = provider => ["openai", "lmstudio", "openai_compatible"].includes(provider);
let modelSelectionEdited = false;
let llmModelsRevision = 0;
let llmModelsTimer;
let llmModelsAbort;
function setModelOptions(names, selected) {
  const values = [...new Set([selected, ...names].filter(Boolean))];
  const placeholder = new Option(tr("Выберите модель"), "");
  placeholder.disabled = true;
  $("llmModel").replaceChildren(placeholder, ...values.map(name => new Option(name, name)));
  $("llmModel").value = selected || "";
}
function setSelectedModel(model) {
  setModelOptions([], model);
  $("llmCustomModel").value = model || "";
  $("llmManualModel").checked = false;
  $("llmCustomModelField").hidden = true;
  $("llmModel").disabled = false;
}
function scheduleLLMModels(delay = 400) {
  clearTimeout(llmModelsTimer);
  llmModelsAbort?.abort();
  const revision = ++llmModelsRevision;
  $("refreshLlmModels").disabled = false;
  // Discard options from the old connection immediately, but retain the choice.
  setModelOptions([], $("llmModel").value);
  $("llmModelsStatus").textContent = tr("Загрузка списка моделей…");
  llmModelsTimer = setTimeout(() => loadLLMModels(revision), delay);
}
async function loadLLMModels(revision) {
  const base = $("llmUrl").value.trim();
  try {
    const url = new URL(base);
    if (!["http:", "https:"].includes(url.protocol)) throw Error();
  } catch (_) {
    $("llmModelsStatus").textContent = tr("Укажите URL API для загрузки моделей");
    return;
  }
  const controller = new AbortController();
  llmModelsAbort = controller;
  $("refreshLlmModels").disabled = true;
  try {
    const result = await request("/llm/models", {method: "POST", cache: "no-store", signal: controller.signal,
      body: JSON.stringify({provider: $("llmProvider").value, base_url: base,
        api_key: compatibleModelProvider($("llmProvider").value) ? $("llmApiKey").value.trim() : "",
        clear_api_key: $("clearLlmApiKey").checked})});
    if (revision !== llmModelsRevision) return;
    if (!Array.isArray(result.models)) throw Error(tr("Некорректный ответ API списка моделей"));
    const names = result.models.filter(name => typeof name === "string" && name.trim());
    const selected = $("llmModel").value;
    setModelOptions(names, selected);
    $("llmModelsStatus").textContent = names.length === 0
      ? tr("Сервер не вернул моделей. Можно указать название вручную.")
      : selected && !names.includes(selected)
        ? tr("Моделей: {0}. Текущая модель отсутствует в списке сервера.", names.length)
        : tr("Доступно моделей: {0}", names.length);
  } catch (error) {
    if (revision !== llmModelsRevision || error.name === "AbortError") return;
    $("llmModelsStatus").textContent = tr("Не удалось загрузить модели: {0}. Можно повторить запрос или указать модель вручную.", error.message);
  } finally {
    if (revision === llmModelsRevision) $("refreshLlmModels").disabled = false;
  }
}
for (const id of ["llmUrl", "llmApiKey"]) $(id).addEventListener("input", () => scheduleLLMModels());
$("clearLlmApiKey").addEventListener("change", () => scheduleLLMModels(0));
$("refreshLlmModels").addEventListener("click", () => scheduleLLMModels(0));
$("llmManualModel").addEventListener("change", () => {
  const manual = $("llmManualModel").checked;
  $("llmCustomModelField").hidden = !manual;
  $("llmModel").disabled = manual;
  if (manual) {
    $("llmCustomModel").value = $("llmModel").value;
    $("llmCustomModel").focus();
  }
});
function savedModelProvider(llm) { return llm.provider || "ollama"; }
function renderModelSettings() {
  const provider = $("llmProvider").value;
  $("remoteModelSettings").hidden = false;
  $("llmUrl").disabled = provider === "llama_cpp";
  $("llmUrl").closest('label').hidden = provider === "llama_cpp";
  $("openaiKeySettings").hidden = !compatibleModelProvider(provider);
  $("lmstudioUrlHint").hidden = provider !== "lmstudio";
  $("compatibleUrlHint").hidden = provider !== "openai_compatible";
  $("openaiUrlHint").hidden = provider !== "openai";
  $("ollamaUrlHint").hidden = provider !== "ollama";
  window.dispatchEvent(new Event("model-settings-rendered"));
}
$("llmProvider").addEventListener("change", () => {
  modelSelectionEdited = true;
  const defaults={ollama:"http://localhost:11434",lmstudio:"http://localhost:1234/v1",openai:"https://api.openai.com/v1"};
  const current=$("llmUrl").value.trim().replace(/\/$/,"");
  if (!current || Object.values(defaults).includes(current) || current==="http://ollama:11434" || current==="http://127.0.0.1:11434") {
    $("llmUrl").value=defaults[$("llmProvider").value] || "";
  }
  $("llmApiKey").value="";
  $("clearLlmApiKey").checked=false;
  if ($("llmProvider").value === "llama_cpp") {
    $("llmUrl").value = 'http://127.0.0.1';
    setSelectedModel('qwen3-4b-q4-k-m');
  }
  renderModelSettings();
  scheduleLLMModels(0);
});
renderModelSettings();

window.addEventListener('local-llm-selected', event => {
  if (!settingsState) return;
  settingsState.llm = event.detail.settings.llm;
  setValue('llmProvider', settingsState.llm.provider);
  setValue('llmUrl', settingsState.llm.base_url);
  setSelectedModel(settingsState.llm.model);
  renderModelSettings(); scheduleLLMModels(0);
});

function populateSettings(data) {
  settingsState = data.settings;
  const s = data.settings;
  const localWeb = Boolean(data.local_web_only);
  $("mobileTab").hidden = false;
  $("directUnavailable").hidden = !localWeb;
  $("saveDirectSettings").disabled = localWeb;
  $("createMobileIdentity").disabled = localWeb;
  $("deploymentHint").textContent = localWeb
    ? tr("Локальная установка. Мобильный доступ через шлюз настраивается в разделе «Удалённое подключение».")
    : tr("Подключайте источники переписки и управляйте анализом прямо здесь. Доступ к панели защищён клиентским сертификатом.");
  $("devicesMetric").hidden = localWeb;
  $("statusMetrics").classList.toggle("local-web", localWeb);
  $("firebaseSettings").hidden = localWeb;
  $("localWebNotice").hidden = !localWeb;
  $("notificationsEyebrow").textContent = localWeb ? "WEB" : "FCM";
  $("dueSoonSetting").hidden = false;
  $("overdueSetting").hidden = false;
  $("scheduleLegend").textContent = localWeb ? tr("Обработка") : tr("Сроки");
  $("publicUrl").disabled = localWeb;
  for (const [key, id] of [["managers", "relationshipManagers"], ["reports", "relationshipReports"]]) {
    $(id).replaceChildren();
    for (const person of s.relationships?.[key] || []) addEmployeeRow(id, person);
  }
  setValue("identityNames", (s.identity.names || []).join(", "));
  populateTimezones(s.server.timezone);
  setValue("publicUrl", s.server.public_url);
  setValue("workStart", s.calendar.workday_start);
  setValue("workEnd", s.calendar.workday_end);
  setValue("planTime", s.calendar.daily_plan_time);
  setValue("initialDays", s.communication_sources.initial_sync_days);
  setValue("nonWorkingDates", (s.calendar.non_working_dates || []).join(", "));
  setValue("workingDates", (s.calendar.working_dates || []).join(", "));
  setValue("meetingAutomation", s.meeting_results?.automation ?? "none");
  signatureImages = structuredClone(s.mail_signature?.images || []);
  renderSignature(s.mail_signature?.text || "");
  setValue("llmUrl", s.llm.base_url);
  setValue("llmProvider", savedModelProvider(s.llm));
  modelSelectionEdited = false;
  renderModelSettings();
  setValue("llmApiKey", "");
  $("clearLlmApiKey").checked = false;
  $("llmKeyState").textContent = data.llm_api_key_configured ? tr("Ключ сохранён") : tr("Ключ не настроен");
  setSelectedModel(s.llm.model);
  scheduleLLMModels(0);
  setValue("contextLength", s.llm.context_length);
  setValue("temperature", s.llm.temperature);
  setValue("autoConfidence", s.llm.auto_create_confidence);
  setValue("completionConfidence", s.llm.possible_completion_confidence);
  setValue("llmTimeout", s.llm.request_timeout_seconds);
  setValue("llmParallel", s.llm.max_parallel_requests ?? 1);
  document.querySelectorAll("[data-llm-correction]").forEach(field => {
    field.value = s.llm_prompt_corrections?.[field.dataset.llmCorrection] || "";
  });
  setValue("batchSize", s.worker.batch_size);
  setValue("attachmentMb", Math.round(s.document_parser.max_bytes / 1048576));
  setValue("attachmentCharacters", s.document_parser.max_characters);
  setValue("parserTimeout", s.document_parser.timeout_seconds);
  setValue("analysisStopWords", (s.analysis_filters?.stop_words || []).join("\n"));
  setValue("analysisExcludedAddresses", (s.analysis_filters?.excluded_addresses || []).join("\n"));
  setValue("workRoleTitle", s.work_role?.title || "");
  setValue("workRoleCriteria", (s.work_role?.criteria || []).join("\n"));
  setValue("dueSoonMinutes", s.notifications.due_soon_minutes);
  setValue("overdueHour", s.notifications.overdue_repeat_hour);
  setValue("notificationMode", s.notifications.mode ?? "immediate");
  $("notificationQuiet").checked = s.notifications.quiet_hours_enabled ?? false;
  setValue("notificationQuietStart", s.notifications.quiet_start ?? "22:00");
  setValue("notificationQuietEnd", s.notifications.quiet_end ?? "08:00");
  $("notificationDaily").checked = s.notifications.daily_summary ?? true;
  setValue("rankingInterval", s.worker.ranking_interval_seconds);
  setValue("pollInterval", s.worker.poll_interval_seconds);
  $("firebaseState").textContent = data.firebase_configured ? tr("Ключ настроен") : tr("Ключ не настроен");
  $("firebaseState").classList.toggle("ok", data.firebase_configured);
	globalThis.SecretaryLLMRouting?.reload().catch(() => {});
}

async function saveSettings(event) {
  let checking = false;
  try {
    if (!settingsState) throw new Error(tr("Настройки ещё не загружены"));
    const setupIdentity = document.body.classList.contains("setup-identity");
    const setupModel = document.body.classList.contains("setup-model");
    const editor = document.body.classList.contains("setup-mode")
      ? $(setupIdentity ? "identitySettings" : "llmSettings")
      : event?.currentTarget?.closest(".panel");
    const fields = editor?.querySelectorAll("input, textarea, select") || [];
    if (![...fields].filter(field => !field.closest("[hidden]"))
      .every(field => field.reportValidity())) return;
    const s = structuredClone(settingsState);
    // Embedding configuration is saved by its own form and may have changed
    // since the common settings form was populated.
    delete s.embedding;
    s.relationships = {};
    for (const [key, id] of [["managers", "relationshipManagers"], ["reports", "relationshipReports"]]) {
      s.relationships[key] = readEmployees(id);
    }
    s.identity.names = csv($("identityNames").value);
    s.server.timezone = $("timezone").value.trim();

    s.calendar.workday_start = $("workStart").value;
    s.calendar.workday_end = $("workEnd").value;
    s.calendar.daily_plan_time = $("planTime").value;
    s.calendar.non_working_dates = csv($("nonWorkingDates").value);
    s.calendar.working_dates = csv($("workingDates").value);
    const signature = signatureText();
    if ($("meetingSignature").querySelector("[data-pending-signature-image]")) throw Error(tr("Выберите изображение подписи или удалите его заглушку"));
    if (signature.length > 4000) throw Error(tr("Подпись слишком длинная"));
    s.meeting_results = { automation: $("meetingAutomation").value };
    delete s.mail_delivery;
    s.mail_signature = { text: signature, images: signatureImages.filter(image => signature.includes(`[[image:${image.id}]]`)) };
    s.communication_sources.initial_sync_days = Number($("initialDays").value);
    const provider = $("llmProvider").value;
    {
      s.llm.base_url = provider === 'llama_cpp' ? 'http://127.0.0.1' : $("llmUrl").value.trim();
      s.llm.provider = provider;
      s.llm.model = ($("llmManualModel").checked ? $("llmCustomModel").value : $("llmModel").value).trim();
      if (!s.llm.model) throw Error(tr("Выберите модель"));
      s.llm.context_length = Number($("contextLength").value);
    }
    s.llm.temperature = Number($("temperature").value);
    s.llm.auto_create_confidence = Number($("autoConfidence").value);
    s.llm.possible_completion_confidence = Number($("completionConfidence").value);
    s.llm.request_timeout_seconds = Number($("llmTimeout").value);
    s.llm.max_parallel_requests = Number($("llmParallel").value);
    s.llm_prompt_corrections = s.llm_prompt_corrections || {};
    document.querySelectorAll("[data-llm-correction]").forEach(field => {
      s.llm_prompt_corrections[field.dataset.llmCorrection] = field.value.trim();
    });
    s.worker.batch_size = Number($("batchSize").value);
    s.document_parser.max_bytes = Number($("attachmentMb").value) * 1048576;
    s.document_parser.max_characters = Number($("attachmentCharacters").value);
    s.document_parser.timeout_seconds = Number($("parserTimeout").value);
    s.analysis_filters = s.analysis_filters || {};
    s.analysis_filters.stop_words = listValues($("analysisStopWords").value);
    s.analysis_filters.excluded_addresses = listValues($("analysisExcludedAddresses").value);
    // Another settings window may have updated either list since this page loaded.
    // Send only filters edited here so an unrelated save cannot restore stale values.
    for (const key of ["stop_words", "excluded_addresses"]) {
      if (JSON.stringify(s.analysis_filters[key]) === JSON.stringify(settingsState.analysis_filters?.[key] || [])) {
        delete s.analysis_filters[key];
      }
    }
    if (Object.keys(s.analysis_filters).length === 0) delete s.analysis_filters;
    s.work_role = {title: $("workRoleTitle").value.trim(), criteria: $("workRoleCriteria").value.split("\n").map(value => value.trim()).filter(Boolean)};
    s.notifications.due_soon_minutes = Number($("dueSoonMinutes").value);
    s.notifications.overdue_repeat_hour = Number($("overdueHour").value);
    s.notifications.mode = $("notificationMode").value;
    s.notifications.quiet_hours_enabled = $("notificationQuiet").checked;
    s.notifications.quiet_start = $("notificationQuietStart").value;
    s.notifications.quiet_end = $("notificationQuietEnd").value;
    s.notifications.daily_summary = $("notificationDaily").checked;
    s.worker.ranking_interval_seconds = Number($("rankingInterval").value);
    s.worker.poll_interval_seconds = Number($("pollInterval").value);
    const modelConnection = value => { const copy = { ...value }; delete copy.max_parallel_requests; return copy; };
    const llmChanged = JSON.stringify(modelConnection(settingsState.llm)) !== JSON.stringify(modelConnection(s.llm)) ||
      Boolean($("llmApiKey").value.trim()) || $("clearLlmApiKey").checked;
    checking = document.body.classList.contains("setup-mode");
    if (checking) window.ConfigurationWidgets.setChecking(true);
    const result = await request("/settings", { method: "PUT", body: JSON.stringify({
      settings: s,

      llm_api_key: compatibleModelProvider(provider) ? $("llmApiKey").value.trim() || null : null,
      clear_llm_api_key: compatibleModelProvider(provider) && $("clearLlmApiKey").checked,
    }) });

    populateSettings(result);
    const scan = result.filter_reconciliation;
    const scanMessage = scan?.state === "queued"
      ? tr(" Проверка архива поставлена в очередь и выполнится в фоне.")
      : scan ? tr(" Архив проверен: исключено {0}, возвращено в очередь {1}.", scan.skipped + scan.ignored, scan.requeued)
      : "";
    toast(tr("Настройки сохранены.{0}", scanMessage));
    loadStatus();
    loadTemporaryCorrections();
    if (checking) {
      await window.ConfigurationWidgets.get(setupIdentity ? "identity" : "llm").verify();
    } else if (!setupIdentity && (llmChanged || setupModel)) {
      document.dispatchEvent(new CustomEvent("secretary:settings-saved", { detail: { llm: true } }));
    }
    const panel = setupIdentity ? "identity" : event?.currentTarget?.closest(".panel")?.id;
    if (!checking && (panel === "identity" || (!setupModel && (panel === "analysis" || panel === "analysisConfig" || panel === "notifications")))) {
      document.dispatchEvent(new CustomEvent("secretary:settings-saved", { detail: { panel } }));
    }
  } catch (error) { toast(error.message, true); }
  finally { if (checking) window.ConfigurationWidgets.setChecking(false); }
}

const sourceKind = { folder: tr("Папка на сервере"), imap: "IMAP", exchange: "Exchange EWS", mts_link: tr("МТС Линк"), external_tasks: tr("Внешний API задач"), plugin: tr("Источник плагина") };
function sourceEndpoint(source) {
  if (pluginsState.some(plugin => !plugin.is_template && plugin.source_id === source.id)) return tr("Источник плагина");
  return source.settings.root || source.settings.host || source.settings.ews_url || source.settings.base_url || tr("Адрес не указан");
}
function escapeText(value) {
  const node = document.createElement("span"); node.textContent = value ?? ""; return node.innerHTML;
}
function escapeAttr(value) {
  return escapeText(value).replaceAll('"', "&quot;").replaceAll("'", "&#39;");
}
const pluginSelectionCatalogs = new Map();
function refreshPluginSelectionCatalogs() {
  for (const plugin of pluginsState) {
    for (const field of plugin.settings_fields || []) {
      const chatMapping = plugin.package_id === "mts_link_meetings" && field.id === "chat_projects";
      if (!chatMapping && (!field.table || !field.catalog_handler)) continue;
      if(field.when && plugin.settings_values?.[field.when.field]!==field.when.equals)continue;
      let selected;
      try { selected = JSON.parse(plugin.settings_values?.[field.id] || "[]"); } catch { continue; }
      if ((field.project_mapping || chatMapping) && selected && !Array.isArray(selected)) selected = Object.keys(selected);
      if (!Array.isArray(selected) || !selected.length) continue;
      const key = `${plugin.id}:${field.id}`;
      const previous = pluginSelectionCatalogs.get(key);
      if (previous?.loading || previous?.labels && selected.every(id => previous.labels.has(id))) continue;
      pluginSelectionCatalogs.set(key, {loading: true, labels: previous?.labels || new Map()});
      void request(chatMapping ? `/mts-link/plugins/${encodeURIComponent(plugin.id)}/channel-catalog` :
        `/plugins/${encodeURIComponent(plugin.id)}/settings/${encodeURIComponent(field.id)}/catalog`,
        chatMapping ? {} : {method: "POST", body: JSON.stringify(field.catalog_search ? {ids:selected} : {})}).then(result => {
        const labels = new Map((result.items || []).map(item => [item.id, item.name]));
        if(field.catalog_search)for(const id of selected)if(!labels.has(id))labels.set(id,id);
        pluginSelectionCatalogs.set(key, {loading: false, labels});
      }).catch(() => {
        pluginSelectionCatalogs.set(key, {loading: false, labels: previous?.labels || new Map()});
      }).finally(() => renderSources());
    }
  }
}
function pluginSettingsMarkup(plugin) {
  const configured = plugin.configuration_complete || plugin.enabled;
  const fields = (plugin.settings_fields || []).filter(field => !field.secret && !field.hidden &&
    (!field.when || plugin.settings_values?.[field.when.field] === field.when.equals));
  return `<div class="plugin-settings">
    ${configured ? `<p>${tr("Настройки сохранены")}</p>` : ""}
    ${fields.map(field => { const value = plugin.settings_values?.[field.id];
      const chatMapping = plugin.package_id === "mts_link_meetings" && field.id === "chat_projects";
      if (field.table || chatMapping) {
        let rows = [];
        try { rows = JSON.parse(value || "[]"); } catch { /* invalid saved value is shown as empty */ }
        const mapped = field.project_mapping || chatMapping;
        const legacy = field.project_mapping && Array.isArray(rows);
        const mapping = mapped && rows && typeof rows === "object" && !Array.isArray(rows) ? rows : {};
        if (mapped && !Array.isArray(rows)) rows = Object.keys(mapping);
        if (!Array.isArray(rows)) rows = [];
        if (field.catalog_handler && !mapped && !rows.length) return "";
        const catalog = pluginSelectionCatalogs.get(`${plugin.id}:${field.id}`);
        const loading = (field.catalog_handler || chatMapping) && rows.some(row => !catalog?.labels?.has(row)) &&
          (!catalog || catalog.loading);
        const objectLabel = chatMapping ? "Чат" : field.id === "group_ids" ? "Группа" : field.id === "project_ids" ? "Репозиторий" : field.label;
        const inheritedProjects = sourcesState.find(source => source.id === plugin.source_id)?.tags || [];
        const inheritedLabel = inheritedProjects.length ? inheritedProjects.map(project => project.path || project.name).join(", ") : tr("Общее пространство");
        const projectLabel = row => legacy ? inheritedLabel : mapping[row] === "root" ? tr("Общее пространство") :
          (tagsState.find(project => project.id === mapping[row])?.path || tagsState.find(project => project.id === mapping[row])?.name || tr("Проект недоступен"));
        const header = mapped ? `<thead><tr><th>${escapeText(tr(objectLabel))}</th><th>${tr(chatMapping ? "Проект" : "Проект приложения")}</th></tr></thead>` : "";
        const body = rows.map(row => `<tr><td>${escapeText(catalog?.labels?.get(row) || (chatMapping ? tr("Название чата недоступно") : row))}</td>${mapped ? `<td>${escapeText(projectLabel(row))}</td>` : ""}</tr>`).join("");
        return `<div class="plugin-status-summary"><strong>${escapeText(tr(field.label))}</strong>${loading ? `<p>${tr("Загрузка списка…")}</p>` :
          `<table>${header}<tbody>${body || `<tr><td colspan="${mapped ? 2 : 1}">${tr("Список пуст")}</td></tr>`}</tbody></table>`}</div>`;
      }
      return value ? `<p>${escapeText(field.label)}: <strong>${escapeText(field.options?.find(option => option.value === value)?.label || value)}</strong></p>` : "";
    }).join("")}
  </div>`;
}

function renderSources() {
  const list = $("sourceList");
  const sources = sourcesState.filter(source => !pluginsState.some(plugin => plugin.is_adapter && plugin.source_id === source.id));
  if (!sources.length) {
    list.innerHTML = `<div class="empty">${tr("Источников пока нет. Подключите почту или коммуникационную платформу.")}</div>`;
    return;
  }
  const rendered = document.createElement("div");
  rendered.innerHTML = sources.map((source) => {
    const plugin = pluginsState.find(item => !item.is_template && item.source_id === source.id);
    const enabled = plugin ? plugin.enabled : source.enabled;
    return `
    <article class="source-card" data-configuration-widget="source:${escapeAttr(source.id)}">
      <div class="source-card-header"><div class="plugin-heading">${plugin?.icon_url ? `<img class="plugin-icon" src="${escapeAttr(plugin.icon_url)}" alt="">` : ""}<div><h3>${escapeText(source.label)}</h3><p>${plugin ? escapeText(pluginsState.find(item => item.id === plugin.package_id)?.label || plugin.package_id || tr("Источник плагина")) : sourceKind[source.source_type] || source.source_type}</p></div></div><span class="badge ${enabled ? "" : "off"}">${enabled ? tr("ВКЛЮЧЁН") : tr("ВЫКЛЮЧЕН")}</span></div>
      ${source.tags.length ? `<div class="source-tags">${source.tags.map((tag) => `<span>${escapeText(tag.path || tag.name)}</span>`).join("")}</div>` : `<div class="source-tags"><span>${tr("Общее пространство")}</span></div>`}
      <div class="source-details"><div>${tr("Подключение")}<strong>${escapeText(sourceEndpoint(source))}</strong></div><div>${tr("Последняя синхронизация")}<strong>${source.last_sync_at ? new Date(source.last_sync_at).toLocaleString() : tr("ещё не запускалась")}</strong></div></div>
      ${source.source_type === "mts_link" ? `<p class="credential-state">${source.refresh_token_configured ? tr("SSO подключён · токены обновляются автоматически") : tr("Автоматическое обновление токенов не настроено")}</p>` : ""}
      ${source.source_type === "folder" ? `<p>${tr("Документов:")} ${Number(source.folder?.document_count || 0)}</p>` : !plugin ? `<p class="credential-state">${source.configuration_verified ? tr("Подключение работает") : tr("Проверить подключение")}</p>` : pluginSettingsMarkup(plugin)}
      ${plugin?.documents ? `<p>${tr("Документов:")} ${Number(plugin.documents.total)} · ${tr("Проиндексировано")}: ${Number(plugin.documents.indexed)} · ${tr("Ожидают индексации")}: ${Number(plugin.documents.pending)} · ${tr("Ошибок индексации")}: ${Number(plugin.documents.failed)}</p>` : ""}
      ${plugin?.adapter_id ? `<p>${tr("Подключение")}: ${escapeText(pluginsState.find(p=>p.id===plugin.adapter_id)?.label || plugin.adapter_id)}</p><button type="button" data-plugin-action="projects" data-id="${escapeAttr(plugin.id)}">${tr("Проекты")}</button>` : ""}
      ${plugin?.runtime_state === "ERROR" && plugin.runtime_error ? `<p class="error">${escapeText(plugin.runtime_error)}</p>` : ""}
      ${source.last_error ? `<div class="source-error">${tr("Последняя ошибка:")} ${escapeText(source.last_error)}</div>` : ""}
      <div class="card-actions">${plugin ? `<button type="button" data-plugin-action="configure" data-id="${escapeAttr(plugin.id)}">${tr("Настроить")}</button><button type="button" data-plugin-action="${plugin.enabled ? "disable" : "enable"}" data-id="${escapeAttr(plugin.id)}">${plugin.enabled ? tr("Деактивировать") : tr("Активировать")}</button><button type="button" class="danger" data-plugin-action="delete" data-id="${escapeAttr(plugin.id)}">${tr("Удалить")}</button>` : `<button data-action="${source.source_type === "folder" ? "scan" : "test"}" data-id="${source.id}">${tr(source.source_type === "folder" ? "Обновить индекс" : "Проверить")}</button><button data-action="edit" data-id="${source.id}">${tr("Изменить")}</button><button class="danger" data-action="delete" data-id="${source.id}">${tr("Удалить")}</button>`}</div>
    </article>`; }).join("");
  list.replaceChildren(...rendered.children);
  sourcesState.forEach(source => window.ConfigurationWidgets?.get(`source:${source.id}`));
}

async function loadSources() {
  try {
    const [sources, status, plugins] = await Promise.all([
      request("/sources"), request("/configuration-widgets").catch(() => ({ widgets: {} })), request("/plugins"),
    ]);
    pluginsState = plugins.items || [];
    renderLogComponentOptions();
    refreshSourceTypeOptions();
    sourcesState = sources.map(source => ({ ...source,
      configuration_verified: Boolean(status.widgets?.[`source:${source.id}`]?.verified) }));
    renderSources();
    renderAdapters();
    showAdapterError();
    refreshPluginSelectionCatalogs();
  } catch (error) { showAdapterError(error.message); toast(error.message, true); }
}

let logsCursor = null;
let logsTimer = null;
let logsGeneration = 0;
let logsEntries = [];

function logComponent(entry) {
  return entry.component === "plugin" ? `plugin:${entry.plugin || ""}` : entry.component;
}

function pluginLogLabel(kind) {
  const known = {Jira: "jira_resources", Confluence: "confluence_resources",
    GitLab: "gitlab_resources"};
  const packageId = known[kind] || kind;
  return pluginsState.find(plugin => plugin.is_template && plugin.id === packageId)?.label || kind;
}

function renderLogComponentOptions() {
  const group = $("logsPluginOptions");
  if (!group) return;
  const select = $("logsComponentFilter");
  const selected = select.value;
  const kinds = new Map();
  for (const plugin of pluginsState) {
    if (!plugin.is_template && plugin.package_id && plugin.package_id !== plugin.id) continue;
    const packageId = plugin.package_id || plugin.id;
    if (packageId === "mts_link_meetings") continue;
    const kind = ({jira_resources: "Jira", confluence_resources: "Confluence",
      gitlab_resources: "GitLab"})[packageId] || packageId;
    kinds.set(kind, plugin.label || kind);
  }
  group.replaceChildren(...[...kinds].sort((a, b) => a[1].localeCompare(b[1])).map(([kind, label]) => {
    const option = document.createElement("option");
    option.value = `plugin:${kind}`;
    option.textContent = label;
    return option;
  }));
  if ([...select.options].some(option => option.value === selected)) select.value = selected;
  else select.value = "all";
  renderLogs();
}

function matchesLogFilter(entry) {
  const filter = $("logsComponentFilter").value;
  if (filter === "all") return true;
  if (filter === "mts_link") return entry.component === "mts_link" || entry.component === "plugin" && entry.plugin === "МТС Линк";
  return logComponent(entry) === filter;
}

function renderLogs() {
  const entries = logsEntries.filter(matchesLogFilter);
  $("logsList").replaceChildren(...entries.slice().reverse().map(logNode));
  $("logsState").textContent = entries.length ? tr("Журнал обновляется автоматически") :
    logsEntries.length ? tr("Для выбранного компонента записей пока нет") : tr("Записей пока нет");
}

function stopLogs() {
  logsGeneration++;
  clearTimeout(logsTimer);
  logsTimer = null;
}

function logNode(entry) {
  const row = document.createElement("li");
  row.className = `log-entry log-${String(entry.level || "info").toLowerCase()}`;
  const time = document.createElement("time");
  time.dateTime = entry.time;
  time.textContent = new Date(entry.time).toLocaleString();
  const source = document.createElement("strong");
  source.textContent = entry.plugin ? pluginLogLabel(entry.plugin) :
    ({ mts_link: "МТС Линк", exchange: "Exchange", imap: "IMAP", worker: tr("Обработчик"), server: tr("Сервер"), application: tr("Приложение"), migrate: tr("Миграции") })[entry.component] || entry.component;
  const level = document.createElement("span");
  level.textContent = entry.level;
  const message = document.createElement("span");
  message.textContent = entry.msg;
  row.append(time, source, level, message);
  if (entry.status) {
    const status = document.createElement("span");
    status.textContent = entry.status;
    row.append(status);
  }
  for (const [key, value] of Object.entries(entry.metrics || {})) {
    const metric = document.createElement("span");
    metric.textContent = `${key}: ${value}`;
    row.append(metric);
  }
  for (const [key, value] of Object.entries(entry.fields || {})) {
    const field = document.createElement("span");
    field.textContent = `${key}: ${typeof value === "string" ? value : JSON.stringify(value)}`;
    row.append(field);
  }
  return row;
}

async function pollLogs(generation) {
  try {
    const suffix = logsCursor === null ? "" : `?after=${logsCursor}`;
    const result = await request(`/logs${suffix}`, { cache: "no-store" });
    if (generation !== logsGeneration) return;
    logsEntries.push(...result.items || []);
    if (logsEntries.length > 1000) logsEntries = logsEntries.slice(-1000);
    if (result.items?.length || logsCursor === null) renderLogs();
    logsCursor = result.next;
    $("logsError").hidden = true;
  } catch (error) {
    if (generation !== logsGeneration) return;
    $("logsError").textContent = error.message;
    $("logsError").hidden = false;
  }
  if (generation === logsGeneration && !document.hidden)
    logsTimer = setTimeout(() => void pollLogs(generation), 1000);
}

function startLogs() {
  stopLogs();
  logsCursor = null;
  logsEntries = [];
  $("logsList").replaceChildren();
  $("logsState").textContent = tr("Загружаем последние 1000 записей…");
  void pollLogs(logsGeneration);
}

$("logsComponentFilter").addEventListener("change", renderLogs);

document.addEventListener("visibilitychange", () => {
  if (document.hidden) stopLogs();
  else if ($("logs").classList.contains("active")) startLogs();
});
window.addEventListener("pagehide", stopLogs);

function showPluginError(message = "") {
  const node = $("pluginError");
  node.textContent = message;
  node.hidden = !message;
}

function compatibleSourceAdapter(adapter, plugin, capability) {
  if (capability.direct_connection) return false;
  const type = capability.adapter_type ? `type:${capability.adapter_type}` : `capability:${capability.id}`;
  const adapterType = adapter.adapter_type ? `type:${adapter.adapter_type}` : `capability:${adapter.capability_id}`;
  return adapter.is_adapter && adapter.package_id === plugin.id && adapterType === type && adapter.enabled && adapter.configuration_complete;
}

function dataSourceCapabilities() {
  return pluginsState.filter(plugin => plugin.is_template).flatMap(plugin =>
    (plugin.source_capabilities || []).filter(capability => capability.permissions?.includes("documents.write"))
      .map(capability => ({plugin, capability})));
}

function selectedDataSource() {
  return dataSourceCapabilities().find(({plugin, capability}) => $("dataSourceType").value === `${plugin.id}:${capability.id}`);
}

function setDataSourceMode() {
  const selected = selectedDataSource();
  $("dataPluginFields").hidden = !selected;
  $("dataPluginFields").querySelectorAll("input,select,button").forEach(input => { input.disabled = !selected; });
  $("dataFolderHint").hidden = Boolean(selected);
  const select = $("dataSourceAdapter");
  select.replaceChildren(new Option(tr("Выберите подключение"), ""));
  if (selected) {
    for (const adapter of pluginsState.filter(p => compatibleSourceAdapter(p, selected.plugin, selected.capability))) select.add(new Option(adapter.label, adapter.id));
    if (select.options.length === 2) select.selectedIndex = 1;
  }
  $("dataAdapterHint").hidden = !selected || select.options.length > 1;
  $("dataAddAdapter").hidden = !selected || select.options.length > 1;
  $("dataSourceSubmit").disabled = Boolean(selected && select.options.length === 1);
}

function openDataSourceDialog() {
  $("dataSourceForm").reset();
  $("dataSourceError").hidden = true;
  $("dataSourceType").replaceChildren(new Option(tr("Локальные папки"), "folder"));
  for (const {plugin, capability} of dataSourceCapabilities()) {
    $("dataSourceType").add(new Option(`${plugin.label} — ${tr(capability.label)}`, `${plugin.id}:${capability.id}`));
  }
  $("dataSourceProject").replaceChildren(new Option(tr("Общее пространство"), ""));
  for (const project of tagsState) $("dataSourceProject").add(new Option(project.path || project.name, project.id));
  setDataSourceMode();
  $("dataSourceDialog").showModal();
}

async function connectDataSource(event) {
  event.preventDefault();
  const button = $("dataSourceSubmit");
  $("dataSourceLabel").value = $("dataSourceLabel").value.trim();
  if (button.disabled || !$("dataSourceForm").reportValidity()) return;
  const selected = selectedDataSource();
  if (!selected) {
    $("dataSourceDialog").close();
    await window.FolderSources.open();
    return;
  }
  const project = $("dataSourceProject").value;
  const payload = {capability_id:selected.capability.id, adapter_id:$("dataSourceAdapter").value,
    label:$("dataSourceLabel").value, tag_ids:project ? [project] : []};
  const controls = [...$("dataSourceForm").querySelectorAll("input,select,button")];
  controls.forEach(control => { control.disabled = true; });
  $("dataSourceForm").dataset.saving = "true";
  $("dataSourceError").hidden = true;
  try {
    const created = await request(`/plugins/${encodeURIComponent(selected.plugin.id)}/sources`, {method:"POST", body:JSON.stringify(payload)});
    $("dataSourceDialog").close();
    await loadSources();
    await openPluginSourceWizard(created.id);
  } catch (error) {
    $("dataSourceError").textContent = error.message;
    $("dataSourceError").hidden = false;
  } finally {
    delete $("dataSourceForm").dataset.saving;
    controls.forEach(control => { control.disabled = false; });
  }
}

function showAdapterError(message = "") {
  $("adapterError").textContent = message;
  $("adapterError").hidden = !message;
}

function renderAdapters() {
  const adapters = pluginsState.filter(plugin => plugin.is_adapter);
  $("adapterList").innerHTML = adapters.length ? adapters.map(adapter => {
    const packageLabel = pluginsState.find(plugin => plugin.id === adapter.package_id)?.label || adapter.package_id;
    return `<article class="source-card" data-adapter-id="${escapeAttr(adapter.id)}">
      <div class="source-card-header"><div class="plugin-heading">${adapter.icon_url ? `<img class="plugin-icon" src="${escapeAttr(adapter.icon_url)}" alt="">` : ""}<div><h3>${escapeText(adapter.label)}</h3><p>${escapeText(packageLabel)}</p></div></div><span class="badge ${adapter.enabled ? "" : "off"}">${adapter.enabled ? tr("ВКЛЮЧЁН") : tr("ВЫКЛЮЧЕН")}</span></div>
      <p class="credential-state">${adapter.configuration_complete ? tr("Подключение настроено") : tr("Требуется настройка подключения")}</p>
      <div class="card-actions"><button type="button" data-plugin-action="configure" data-id="${escapeAttr(adapter.id)}">${tr("Настроить")}</button><button type="button" data-plugin-action="${adapter.enabled ? "disable" : "enable"}" data-id="${escapeAttr(adapter.id)}">${adapter.enabled ? tr("Деактивировать") : tr("Активировать")}</button><button type="button" class="danger" data-plugin-action="delete" data-id="${escapeAttr(adapter.id)}">${tr("Удалить")}</button></div>
    </article>`;
  }).join("") : `<div class="empty">${tr("Подключений пока нет. Добавьте подключение к внешней системе.")}</div>`;
}

function openAdapterDialog() {
  $("adapterForm").reset();
  $("adapterFormError").hidden = true;
  const select = $("adapterType");
  select.replaceChildren();
  for (const plugin of pluginsState.filter(item => item.is_template && !item.is_adapter)) {
    const types = new Set();
    for (const capability of plugin.source_capabilities || []) {
      if (capability.direct_connection) continue;
      const type = capability.adapter_type ? `type:${capability.adapter_type}` : `capability:${capability.id}`;
      if (types.has(type)) continue;
      types.add(type);
      const option = new Option(capability.adapter_type ? (plugin.label || plugin.id) : `${plugin.label || plugin.id} — ${capability.label}`, `${plugin.id}:${capability.id}`);
      option.dataset.adapterType = type;
      option.dataset.packageId = plugin.id;
      option.dataset.capabilityId = capability.id;
      select.add(option);
    }
  }
  const empty = !select.options.length;
  $("adapterEmpty").hidden = !empty;
  $("adapterSubmit").disabled = empty;
  select.disabled = empty;
  $("adapterLabel").disabled = empty;
  $("adapterDialog").showModal();
}

async function createAdapter(event) {
  event.preventDefault();
  const button = $("adapterSubmit");
  $("adapterLabel").value = $("adapterLabel").value.trim();
  if (button.disabled || !$("adapterForm").reportValidity()) return;
  const option = $("adapterType").selectedOptions[0];
  const label = $("adapterLabel").value.trim();
  if (!option || !label) return;
  button.disabled = true;
  $("adapterForm").dataset.saving = "true";
  const controls = ["adapterType", "adapterLabel", "closeAdapterDialog", "cancelAdapterDialog"].map($);
  controls.forEach(control => { control.disabled = true; });
  $("adapterFormError").hidden = true;
  try {
    const created = await request(`/plugins/${encodeURIComponent(option.dataset.packageId)}/adapters`, {
      method: "POST", body: JSON.stringify({label, capability_id: option.dataset.capabilityId}),
    });
    $("adapterDialog").close();
    await loadSources();
    await openPluginSourceWizard(created.id);
  } catch (error) {
    $("adapterFormError").textContent = error.message;
    $("adapterFormError").hidden = false;
  } finally {
    button.disabled = false;
    delete $("adapterForm").dataset.saving;
    controls.forEach(control => { control.disabled = false; });
  }
}

function renderPlugins() {
  const list = $("pluginList");
  const packages = pluginsState.filter(plugin => !plugin.is_adapter && (plugin.is_template || !plugin.package_id || plugin.id === plugin.package_id));
  if (!packages.length) {
    list.innerHTML = `<div class="empty">${tr("Плагины ещё не загружены")}</div>`;
    return;
  }
  list.innerHTML = packages.map(plugin => `
    <article class="source-card plugin-card" data-plugin-id="${escapeAttr(plugin.id)}">
      <div class="plugin-card-main"><div class="source-card-header"><div class="plugin-heading">${plugin.icon_url ? `<img class="plugin-icon" src="${escapeAttr(plugin.icon_url)}" alt="">` : ""}<div><h3>${escapeText(plugin.label || plugin.id)}</h3><p>${escapeText(plugin.id)}${plugin.package_version ? ` · ${escapeText(plugin.package_version)}` : ""}${plugin.is_adapter ? ` · ${tr("Подключение")}` : plugin.kind === "workflow" ? " · Процесс" : plugin.capability_id ? ` · ${tr("Источник плагина")}` : ""}</p></div></div>
        </div>
      </div>
      <div class="card-actions plugin-card-delete"><button type="button" class="danger" data-plugin-action="delete" data-id="${escapeAttr(plugin.id)}">${tr("Удалить")}</button></div>
    </article>`).join("");
}

async function loadPlugins(force = false) {
  try {
    const result = await request("/plugins", { cache: "no-store" });
    pluginsState = result.items || [];
    renderLogComponentOptions();
    renderPlugins();
    renderAdapters();
    refreshSourceTypeOptions();
    showPluginError();
  } catch (error) { showPluginError(error.message); }
}

async function uploadPlugin(event) {
  event.preventDefault();
  const file = $("pluginPackage").files?.[0];
  if (!file || !file.name.toLowerCase().endsWith(".secretary-plugin")) {
    showPluginError(tr("Выберите пакет .secretary-plugin"));
    return;
  }
  const button = $("pluginUploadButton");
  button.disabled = true;
  showPluginError();
  try {
    const response = await fetch("/api/v1/admin/plugins/packages", {
      method: "POST", headers: { "Content-Type": "application/octet-stream", "X-Plugin-Filename": file.name }, body: file,
    });
    const result = await response.json().catch(() => ({}));
    if (!response.ok) throw new Error(result.detail || tr("Не удалось загрузить плагин"));
    $("pluginUploadForm").reset();
    await Promise.all([loadPlugins(true), loadSources()]);
    if (result.reconfigure_ids?.length) {
      toast(tr("Настройки плагина изменились. Проверьте подключения в мастере настройки."), true);
      await startPluginUpgradeWizards(result.reconfigure_ids);
    }
  } catch (error) { showPluginError(error.message); }
  finally { button.disabled = false; }
}

async function pluginAction(event) {
  const button = event.target.closest("[data-plugin-action]");
  if (!button) return;
  const id = button.dataset.id;
  const action = button.dataset.pluginAction;
 if(action === "projects") {
  const plugin=pluginsState.find(p=>p.id===button.dataset.id);
  const source=sourcesState.find(s=>s.id===plugin?.source_id);
  if(!source) return;
  const selected=new Set((source.tags||[]).map(t=>t.id));
  const dialog=document.createElement("dialog");
  dialog.innerHTML=`<form><h3>${tr("Проекты")}</h3>${tagsState.map(tag=>`<label class="tag-option"><input type="checkbox" value="${escapeAttr(tag.id)}" ${selected.has(tag.id)?"checked":""}><span>${escapeText(tag.path||tag.name)}</span></label>`).join("")}<p>${tr("Без проекта — общее пространство")}</p><p data-error role="alert"></p><button type="button" data-close>${tr("Отмена")}</button><button type="submit">${tr("Сохранить")}</button></form>`;
  dialog.querySelector("[data-close]").onclick=()=>dialog.close();
  dialog.addEventListener("close",()=>dialog.remove());
  dialog.querySelector("form").onsubmit=async e=>{
   e.preventDefault();const submit=dialog.querySelector('[type="submit"]');submit.disabled=true;
   try {await request(`/plugins/${encodeURIComponent(plugin.id)}/projects`,{method:"PUT",body:JSON.stringify({tag_ids:[...dialog.querySelectorAll('input:checked')].map(i=>i.value)})});dialog.close();await loadSources();}
   catch(error){dialog.querySelector('[data-error]').textContent=error.message;}finally{submit.disabled=false;}
  };
  document.body.append(dialog);dialog.showModal();return;
 }
  if (action === "configure") {
    await openPluginSourceWizard(id);
    return;
  }
  if (action === "plugin-auth") {
    const selected = pluginsState.find(plugin => plugin.id === id &&
      plugin.auth_flows?.some(flow => flow.id === button.dataset.flowId));
    if (!pluginAuthAvailable || !selected) return;
    pluginAuthRequestId = crypto.randomUUID();
    button.disabled = true;
    showPluginError("");
    window.postMessage({ channel: "improver-plugin-auth-v1", from: "admin", action: "start",
      flowId: pluginAuthRequestId, pluginId: id, authFlowId: button.dataset.flowId }, location.origin);
    return;
  }
  if (action === "delete") {
    const plugin = pluginsState.find(item => item.id === id);
    const message = plugin?.is_adapter ?
      tr("Удалить подключение «{0}»? Его настройки подключения будут удалены.", plugin.label || id) : plugin?.is_template || !plugin?.package_id || plugin.package_id === id ?
      tr("Удалить плагин «{0}» и все его источники? Их настройки будут удалены.", plugin?.label || id) :
      tr("Удалить источник «{0}»? Его настройки будут удалены.", plugin?.label || id);
    if (!confirm(message)) return;
  }
  button.disabled = true;
  showPluginError();
  showAdapterError();
  try {
    const path = `/plugins/${encodeURIComponent(id)}${action === "delete" ? "" : "/" + action}`;
    try {
      await request(path, {method: action === "delete" ? "DELETE" : "POST"});
    } catch (error) {
      if (action !== "enable" || error.status !== 409 || !error.message.includes("Конфликт правил ресурсов") ||
        !confirm(`${error.message}\n${tr("Передать правила этому плагину?")}`)) throw error;
      await request(path, {method: "POST", body: JSON.stringify({replace_conflicting_rules: true})});
    }
    await Promise.all([loadPlugins(true), loadSources()]);
  } catch (error) { if (button.closest("#adapterList")) showAdapterError(error.message); else if (button.closest("#sourceList")) toast(error.message, true); else showPluginError(error.message); }
  finally { button.disabled = false; }
}

function selectedPluginCapability() {
  const value = $("sourceType").value;
  if (!value.startsWith("plugin:")) return null;
  const [, packageID, capabilityID] = value.split(":");
  const plugin = pluginsState.find(item => item.id === packageID && item.is_template);
  const capability = plugin?.source_capabilities?.find(item => item.id === capabilityID);
  return capability ? {plugin, capability} : null;
}

function refreshSourceTypeOptions() {
  const select = $("sourceType");
  const current = select.value;
  select.querySelectorAll('option[data-plugin-option]').forEach(option => option.remove());
  for (const plugin of pluginsState.filter(item => item.is_template)) {
    for (const capability of plugin.source_capabilities || []) {
      const option = new Option(`${plugin.label || plugin.id} — ${capability.label}`, `plugin:${plugin.id}:${capability.id}`);
      option.dataset.pluginOption = "";
      select.add(option);
    }
  }
  if ([...select.options].some(option => option.value === current)) select.value = current;
  if ($("sourceDialog").open) setSourceDialogMode();
}

function setSourceDialogMode() {
  const selected = selectedPluginCapability();
  const isPlugin = Boolean(selected);
  $("nativeSourceFields").hidden = isPlugin;
  $("pluginSourceFields").hidden = !isPlugin;
  $("nativeSourceFields").querySelectorAll("input, select, textarea, button").forEach(input => { input.disabled = isPlugin; });
  $("pluginSourceLabel").disabled = !isPlugin;
  $("pluginSourceLabel").required = isPlugin;
 const adapterSelect=$("pluginSourceAdapter");
 const needsAdapter = isPlugin && !selected.capability.direct_connection;
 adapterSelect.disabled=!needsAdapter;adapterSelect.required=needsAdapter;
 adapterSelect.closest("label").hidden=!needsAdapter;
 if(isPlugin) {
  const current=adapterSelect.value;
  adapterSelect.replaceChildren(new Option(tr("Выберите подключение"),""));
  for(const adapter of pluginsState.filter(p=>compatibleSourceAdapter(p, selected.plugin, selected.capability))) adapterSelect.add(new Option(adapter.label,adapter.id));
  if([...adapterSelect.options].some(o=>o.value===current)) adapterSelect.value=current;
 }
  $("credentialLabel").textContent = $("sourceType").value === "mts_link" ? "Access token" : tr("Пароль или токен");
  $("sourceSubmit").textContent = isPlugin ? tr("Добавить источник") : tr("Сохранить источник");
}

const collapsedProjects = new Set();
function projectDescendant(id, ancestor) {
  const byID = new Map(tagsState.map(p=>[p.id,p]));
  const seen = new Set();
  while (id && !seen.has(id)) {
    if (id === ancestor) return true;
    seen.add(id); id=byID.get(id)?.parent_id;
  }
  return false;
}
function projectParentOptions(current = "", excluded = "") {
  return `<option value="">${tr("Общее пространство")}</option>` + tagsState.filter(p=>!excluded || !projectDescendant(p.id,excluded)).map(p=>`<option value="${escapeAttr(p.id)}" ${p.id===current?'selected':''}>${escapeText(p.path || p.name)}</option>`).join("");
}
function renderTags() {
  const list = $("tagList"), parent=$("newTagParent"), selected=parent.value;
  parent.innerHTML=projectParentOptions(selected);
  if (!tagsState.length) { list.innerHTML=`<div class="empty">${tr("Справочник пуст. Добавьте первый проект.")}</div>`; return; }
  list.innerHTML=tagsState.filter(tag=>![...collapsedProjects].some(id=>id!==tag.id && projectDescendant(tag.id,id))).map(tag=>{
    const children=tagsState.some(p=>p.parent_id===tag.id);
    return `<article class="tag-row project-tree-row" data-tag-id="${tag.id}" style="margin-inline-start:${Math.min(Number(tag.depth)||0,12)*16}px">
      <div class="project-heading">${children?`<button data-tag-action="toggle" data-id="${tag.id}" aria-expanded="${!collapsedProjects.has(tag.id)}" aria-label="${tr("Подпроекты")}">${collapsedProjects.has(tag.id)?'▸':'▾'}</button>`:''}<span>${escapeText(tag.path || tag.name)}</span></div>
      <label>${tr("Название проекта")}<input class="tag-name" maxlength="100" value="${escapeAttr(tag.name)}"></label>
      <label>${tr("Родительский проект")}<select class="tag-parent">${projectParentOptions(tag.parent_id,tag.id)}</select></label>
      <span class="tag-usage">${tr("Источников:")} ${tag.source_count}</span>
      <div class="card-actions"><button data-tag-action="child" data-id="${tag.id}">${tr("Добавить подпроект")}</button><button data-tag-action="save" data-id="${tag.id}">${tr("Сохранить")}</button><button class="danger" data-tag-action="delete" data-id="${tag.id}">${tr("Удалить")}</button></div>
    </article>`;
  }).join("");
}

async function loadTags() {
  try { tagsState = await request("/tags"); renderTags(); renderSources(); } catch (error) { toast(error.message, true); }
}

async function createTag(event) {
  event.preventDefault();
  const input = $("newTagName");
  const name = input.value.trim();
  if (!name) return;
  try {
    await request("/tags", { method: "POST", body: JSON.stringify({ name, parent_id: $("newTagParent").value || null }) });
    input.value = "";
    toast(tr("Проект добавлен"));
    await loadTags();
    document.dispatchEvent(new CustomEvent("secretary:widget-saved", { detail: { id: "tags" } }));
  } catch (error) { toast(error.message, true); }
}

async function tagAction(event) {
  const button = event.target.closest("button[data-tag-action]");
  if (!button) return;
  const tag = tagsState.find((item) => item.id === button.dataset.id);
  if (!tag) return;
  if (button.dataset.tagAction === "toggle") {
    if (collapsedProjects.has(tag.id)) collapsedProjects.delete(tag.id); else collapsedProjects.add(tag.id);
    renderTags(); return;
  }
  if (button.dataset.tagAction === "child") {
    $("newTagParent").value=tag.id; $("newTagName").focus(); return;
  }
  if (button.dataset.tagAction === "delete") {
    const suffix = tag.source_count
      ? tr(" Он будет снят с {0} источник(ов).", tag.source_count)
      : "";
    if (!confirm(tr("Удалить проект «{0}»?{1}", tag.name, suffix))) return;
    try {
      await request(`/tags/${tag.id}`, { method: "DELETE" });
      toast(tr("Проект удалён"));
      await Promise.all([loadTags(), loadSources()]);
      document.dispatchEvent(new CustomEvent("secretary:widget-saved", { detail: { id: "tags" } }));
    } catch (error) { toast(error.message, true); }
    return;
  }
  const row = button.closest(".tag-row");
  const name = row.querySelector(".tag-name").value.trim();
  if (!name) return toast(tr("Название проекта не может быть пустым"), true);
  button.disabled = true;
  try {
    await request(`/tags/${tag.id}`, { method: "PUT", body: JSON.stringify({ name, parent_id: row.querySelector(".tag-parent").value || null }) });
    toast(tr("Проект сохранён"));
    document.dispatchEvent(new CustomEvent("secretary:widget-saved", { detail: { id: "tags" } }));
    await Promise.all([loadTags(), loadSources()]);
  } catch (error) { toast(error.message, true); }
  finally { button.disabled = false; }
}

function renderSourceTagPicker(selectedTags = []) {
  const selected = new Set(selectedTags.map((tag) => tag.id));
  const picker = $("sourceTagPicker");
  if (!tagsState.length) {
    picker.innerHTML = `<p class="hint">${tr("Справочник пуст. Сначала добавьте проект во вкладке «Проекты».")}</p>`;
    return;
  }
  picker.innerHTML = tagsState.map((tag) => `
    <label class="tag-option"><input type="checkbox" value="${tag.id}" ${selected.has(tag.id) ? "checked" : ""}><span>${escapeText(tag.path || tag.name)}</span></label>`).join("");
}

function sourceFields(type, values = {}) {
  if (type === "external_tasks") return `<p class="hint">${tr("Задачи загружаются через защищённый API по идентификатору источника. Пароль или токен не требуется; доступ защищён клиентским сертификатом.")}</p>`;
  if (type === "imap") return `
    <div class="inline"><label>${tr("IMAP-сервер")}<input data-setting="host" value="${escapeAttr(values.host || "")}" required></label><label>${tr("Порт")}<input data-setting="port" type="number" value="${Number(values.port) || 993}" required></label></div>
    <label class="toggle"><input data-setting="tls" type="checkbox" ${values.tls !== false ? "checked" : ""}><span>${tr("TLS включён")}</span></label>
    <label>${tr("Имя пользователя")}<input data-setting="username" value="${escapeAttr(values.username || "")}" required></label>
    <div class="inline"><label>${tr("Входящие")}<input data-setting="inbox_folder" value="${escapeAttr(values.inbox_folder || "INBOX")}"></label><label>${tr("Отправленные")}<input data-setting="sent_folder" value="${escapeAttr(values.sent_folder || "Sent")}"></label></div>`;
  if (type === "exchange") return `
    <label>URL EWS<input data-setting="ews_url" type="url" value="${escapeAttr(values.ews_url || "")}" placeholder="https://mail.example.ru/EWS/Exchange.asmx" required></label>
    <label>${tr("Основной почтовый адрес")}<input data-setting="primary_smtp_address" type="email" value="${escapeAttr(values.primary_smtp_address || "")}" required></label>
    <div class="inline"><label>${tr("Имя пользователя")}<input data-setting="username" value="${escapeAttr(values.username || "")}" required></label><label>${tr("Аутентификация")}<select data-setting="auth_type"><option value="ntlm">NTLM</option><option value="basic">Basic</option><option value="digest">Digest</option></select></label></div>`;
  return `<label>${tr("URL шлюза МТС Линк")}<input data-setting="base_url" type="url" value="${escapeAttr(values.base_url || "https://gw.mts-link.ru")}" required></label><label>${tr("Интервал опроса, секунд")}<input data-setting="poll_interval_seconds" type="number" min="10" value="${Number(values.poll_interval_seconds) || 900}" required></label><p class="hint">${tr("Этот старый источник использует сохранённый токен. Для корпоративного SSO создайте источник из плагина МТС Линк.")}</p>`;
}

const MTS_LINK_DEFAULT_PATTERN = String.raw`^https://mts\.mts-link\.ru/j/MTC/(?P<meeting_id>\d+)(?:/[^?#]*)?(?:\?[^#]*)?(?:#.*)?$`;
let sourceLinkDrafts = {};
let sourceLinkType = "imap";
function defaultSourceLinkPatterns(type) {
  return type === "mts_link" ? [MTS_LINK_DEFAULT_PATTERN] : [];
}

function openSourceDialog(source = null) {
  if (source?.source_type === "folder") return window.FolderSources.open(source);
  sourceLinkCheckSerial++;
  refreshSourceTypeOptions();
  editingSourceId = source?.id || null;
  setSourceFormError();
  $("sourceDialogTitle").textContent = source ? tr("Изменить источник") : tr("Подключить источник");
  $("sourceType").value = source?.source_type || "imap";
  $("sourceType").disabled = Boolean(source);
  setValue("sourceId", source?.id || ""); $("sourceId").readOnly = Boolean(source);
  setValue("sourceLabel", source?.label || ""); $("sourceEnabled").checked = source?.enabled ?? true;
  setValue("sourceAssignmentDays", source ? (source.settings?.initial_assignment_days ?? "") : (settingsState?.communication_sources?.initial_sync_days ?? 30));
  $("sourceAssignmentDays").required = !source || source.settings?.initial_assignment_days != null;
  $("sourceAssignmentLegacyHint").hidden = !source || source.settings?.initial_assignment_days != null;
  renderSourceTagPicker(source?.tags || []);
  $("sourceCredential").value = "";
  sourceLinkType = $("sourceType").value;
  sourceLinkDrafts = {};
  const patterns = source?.settings?.link_patterns ?? defaultSourceLinkPatterns(sourceLinkType);
  $("sourceLinkPatterns").value = patterns.join("\n");
  $("sourceLinkRules").open = Boolean(patterns.length);
  $("sourceLinkTestUrl").value = "";
  $("sourceLinkTestResult").textContent = "";
  $("credentialHint").textContent = source?.credential_configured ? tr("оставьте пустым, чтобы сохранить текущий") : tr("обязателен при первом подключении");
  $("sourceFields").innerHTML = sourceFields($("sourceType").value, source?.settings || {});
  const authType = document.querySelector('#sourceFields [data-setting="auth_type"]');
  if (authType) authType.value = source?.settings?.auth_type || "ntlm";
  $("pluginSourceLabel").value = "";
  setSourceDialogMode();
  $("sourceDialog").showModal();
}

function readSourceSettings() {
  const result = {};
  document.querySelectorAll("#sourceFields [data-setting]").forEach((input) => {
    let value = input.type === "checkbox" ? input.checked : input.value.trim();
    if (input.type === "number") value = Number(value);
    result[input.dataset.setting] = value;
  });
  const patterns = listValuesByLine($("sourceLinkPatterns").value);
  result.link_patterns = patterns;
  const days = $("sourceAssignmentDays").value.trim();
  if (days !== "") result.initial_assignment_days = Number(days);
  return result;
}

function listValuesByLine(value) {
  return value.split(/\r?\n/).map(line => line.trim()).filter(Boolean);
}

let sourceLinkCheckSerial = 0;
async function testSourceLink() {
  const serial = ++sourceLinkCheckSerial;
  const url = $("sourceLinkTestUrl").value.trim();
  if (!url) { $("sourceLinkTestResult").textContent = tr("Введите ссылку для проверки."); return; }
  $("sourceLinkTestResult").textContent = tr("Проверяем…");
  const body = { source_id: $("sourceId").value.trim() || "new_source", source_type: $("sourceType").value,
    patterns: listValuesByLine($("sourceLinkPatterns").value), url };
  try {
    const data = await request("/source-link-preview", { method: "POST", body: JSON.stringify(body) });
    if (serial !== sourceLinkCheckSerial) return;
    $("sourceLinkTestResult").textContent = data.matches.length
      ? data.matches.map(match => tr("Источник: {0} ({1}); meeting_id: {2}", $("sourceType").selectedOptions[0].textContent, match.source_id, match.meeting_id)).join("\n")
      : tr("Ни одно правило не подошло к ссылке.");
  } catch (error) { if (serial === sourceLinkCheckSerial) $("sourceLinkTestResult").textContent = error.message; }
}

async function saveSource(event) {
  event.preventDefault();
  const checking = document.body.classList.contains("setup-mode");
  if (checking) window.ConfigurationWidgets.setChecking(true);
  try {
  const selected = selectedPluginCapability();
  if (selected) {
    setSourceFormError();
    const submit = $("sourceSubmit");
    submit.disabled = true;
    submit.textContent = tr("Сохраняем…");
    try {
      const body = {capability_id: selected.capability.id, adapter_id:selected.capability.direct_connection ? "" : $("pluginSourceAdapter").value, label: $("pluginSourceLabel").value.trim()};
      const created = await request(`/plugins/${encodeURIComponent(selected.plugin.id)}/sources`, {
        method: "POST", body: JSON.stringify(body),
      });
      $("sourceDialog").close();
      await loadSources();
      renderPlugins();
      if (created.id) await openPluginSourceWizard(created.id);
    } catch (error) { setSourceFormError(error.message); }
    finally { submit.disabled = false; submit.textContent = tr("Добавить источник"); }
    return;
  }
  if (!$("sourceAssignmentDays").reportValidity()) return;
  setSourceFormError();
  const submit = $("sourceSubmit");
  submit.disabled = true;
  submit.textContent = tr("Сохраняем…");
  const tag_ids = [...document.querySelectorAll('#sourceTagPicker input[type="checkbox"]:checked')].map((input) => input.value);
  const payload = { id: $("sourceId").value.trim(), label: $("sourceLabel").value.trim(), source_type: $("sourceType").value, enabled: $("sourceEnabled").checked, settings: readSourceSettings(), credential: $("sourceCredential").value || null, tag_ids };
  try {
    await request(editingSourceId ? `/sources/${editingSourceId}` : "/sources", { method: editingSourceId ? "PUT" : "POST", body: JSON.stringify(payload) });
    if (document.body.classList.contains("setup-mode")) {
      const verified = await window.ConfigurationWidgets.get(`source:${payload.id}`).verify();
      if (!verified) return;
    } else {
      $("sourceDialog").close();
      document.dispatchEvent(new CustomEvent("secretary:source-saved", { detail: { sourceId: payload.id } }));
    }
    toast(tr("Источник сохранён")); await Promise.all([loadSources(), loadTags()]); loadStatus();
  } catch (error) {
    setSourceFormError(error.message);
  } finally {
    submit.disabled = false;
    submit.textContent = tr("Сохранить источник");
  }
  } finally { if (checking) window.ConfigurationWidgets.setChecking(false); }
}

async function sourceAction(event) {
  const button = event.target.closest("button[data-action]"); if (!button) return;
  const source = sourcesState.find((item) => item.id === button.dataset.id); if (!source) return;
  if (source.source_type === "folder") {
    if (button.dataset.action === "edit") return window.FolderSources.open(source);
    if (button.dataset.action === "scan") {
      button.disabled = true;
      try { await request(`/sources/${source.id}/scan`, {method:"POST"}); toast(tr("Индексация запланирована")); }
      catch (error) { toast(error.message,true); } finally { button.disabled=false; }
      return;
    }
  }
  const widget = window.ConfigurationWidgets?.get(`source:${source.id}`);
  if (button.dataset.action === "edit") return widget ? widget.configure() : openSourceDialog(source);
  if (button.dataset.action === "delete") {
    if (!confirm(source.source_type === "folder" ? tr("Отключить папку и удалить её поисковый индекс? Файлы сохранятся.") : tr("Удалить источник «{0}» вместе со всеми его переписками, задачами и вложениями? Ручные задачи сохранятся.", source.label))) return;
    try { await request(`/sources/${source.id}`, { method: "DELETE" }); toast(tr("Источник и связанные данные удалены")); await loadSources(); loadStatus(); } catch (error) { toast(error.message, true); }
    return;
  }
  button.disabled = true; button.textContent = tr("Проверяем…");
  try {
    if (widget) await widget.verify();
    else { await request(`/sources/${source.id}/test`, { method: "POST" }); toast(tr("Подключение работает")); }
  } catch (error) { toast(error.message, true); }
  finally { button.disabled = false; button.textContent = tr("Проверить"); await loadSources(); }
}

async function loadStatus() {
  try {
    const status = await request("/status");
    $("healthDot").classList.add("ok"); $("healthText").textContent = tr("Сервер работает");
    $("metricSources").textContent = status.sources; $("metricTasks").textContent = status.tasks; $("metricDevices").textContent = status.devices; $("metricModels").textContent = status.llm_connections ?? "—";
  } catch (_) { $("healthText").textContent = tr("Сервер недоступен"); }
}

async function loadTemporaryCorrections() {
  const result = await request("/llm-temporary-corrections");
  const items = result.items || [];
  const section = $("temporaryCorrections");
  section.hidden = items.length === 0;
  const list = $("temporaryCorrectionsList");
  list.replaceChildren();
  const historyByID = new Map();
  for (const event of result.history || []) {
    if (!historyByID.has(event.correction_id)) historyByID.set(event.correction_id, []);
    historyByID.get(event.correction_id).push(event);
  }
  const statusLabels = {active: "Активна", manual_disabled: "Отключена пользователем", disabled_by_fix: "Отключена исправлением", needs_review: "Требует проверки"};
  for (const item of items) {
    const article = document.createElement("article");
    const heading = document.createElement("h4");
    heading.textContent = `${item.request_type} · ${statusLabels[item.status] || item.status}`;
    const text = document.createElement("p");
    text.textContent = item.rule_text;
    const details = document.createElement("p");
    details.className = "hint";
    details.textContent = [item.scope === "systemic" ? "Системная проблема" : "Индивидуальная коррекция", item.scope === "systemic" && !item.release_fix_eligible && "Исключена из бэклога", item.status_reason, item.fixed_version && `Версия ${item.fixed_version}`].filter(Boolean).join(" · ");
    article.append(heading, text, details);
    const issue = document.createElement("p");
    issue.className = "correction-issue";
    issue.append("issue_id: ");
    if (item.issue_id) {
      const id = document.createElement("code");
      id.textContent = item.issue_id;
      issue.append(id);
    } else {
      const absence = document.createElement("span");
      absence.className = "hint";
      absence.textContent = item.scope === "individual"
        ? tr("Не присваивается индивидуальной коррекции")
        : tr("Не назначен");
      issue.append(absence);
    }
    article.append(issue);
    const history = historyByID.get(item.correction_id) || [];
    if (history.length) {
      const disclosure = document.createElement("details");
      const summary = document.createElement("summary");
      summary.textContent = tr("История");
      disclosure.append(summary);
      for (const event of history) {
        const line = document.createElement("p");
        line.textContent = `${new Date(event.changed_at).toLocaleString()} · ${statusLabels[event.new_status] || event.new_status} · ${event.reason}`;
        disclosure.append(line);
      }
      article.append(disclosure);
    }
    if (item.status !== "manual_disabled") {
      const button = document.createElement("button");
      button.type = "button";
      button.textContent = tr("Отключить");
      button.addEventListener("click", async () => {
        button.disabled = true;
        try {
          await request(`/llm-temporary-corrections/${encodeURIComponent(item.correction_id)}/disable`, {method: "POST"});
          await loadTemporaryCorrections();
        } catch (error) { toast(error.message, true); button.disabled = false; }
      });
      article.append(button);
    }
    list.append(article);
  }
}

function registerModelContextTools() {
  const context = document.modelContext;
  if (!context?.registerTool) return;
  const lifecycle = new AbortController();
  window.addEventListener("pagehide", () => lifecycle.abort(), { once: true });
  const register = (tool) => {
    try {
      Promise.resolve(context.registerTool(tool, { signal: lifecycle.signal })).catch(() => {});
    } catch (_) {
      // WebMCP is optional; the visible interface and REST API remain available.
    }
  };

  register({
    name: "read_communication_sources",
    title: tr("Прочитать источники Improver"),
    description: tr("Возвращает настроенные IMAP, Exchange и МТС Линк подключения без секретов."),
    inputSchema: { type: "object", properties: {}, additionalProperties: false },
    annotations: { readOnlyHint: true, untrustedContentHint: true },
    async execute() {
      const sources = await request("/sources");
      sourcesState = sources;
      renderSources();
      return { sources };
    },
  });

  register({
    name: "save_communication_source",
    title: tr("Сохранить источник Improver"),
    description: tr("Создаёт или обновляет одно подключение переписки и обновляет видимый список."),
    inputSchema: {
      type: "object",
      properties: {
        id: { type: "string", pattern: "^[a-zA-Z0-9_-]+$", maxLength: 128 },
        label: { type: "string", minLength: 1, maxLength: 255 },
        source_type: { type: "string", enum: ["imap", "exchange", "mts_link", "external_tasks"] },
        enabled: { type: "boolean" },
        settings: { type: "object" },
        credential: { type: ["string", "null"] },
        tag_ids: { type: "array", items: { type: "string", format: "uuid" } },
      },
      required: ["id", "label", "source_type", "enabled", "settings"],
      additionalProperties: false,
    },
    annotations: { readOnlyHint: false, untrustedContentHint: true },
    async execute(input) {
      if (!input || typeof input !== "object" || Array.isArray(input) ||
          !input.id || !input.label || !input.source_type ||
          !input.settings || typeof input.settings !== "object" || Array.isArray(input.settings)) {
        throw new Error(tr("Неверные параметры источника"));
      }
      const current = await request("/sources");
      const exists = current.some((source) => source.id === input.id);
      const source = await request(`/sources/${exists ? input.id : ""}`.replace(/\/$/, ""), {
        method: exists ? "PUT" : "POST",
        body: JSON.stringify({ ...input, credential: input.credential || null }),
      });
      await loadSources();
      await loadStatus();
      return { id: source.id, saved: true, credential_configured: source.credential_configured };
    },
  });
}

// The server PNG uses six pixels per QR module. Preserve integer module widths
// when fitting it to the page; arbitrary CSS scaling makes dense codes unreadable.
function fitConnectionQR(image) {
  if (!image.getAttribute("src") || !image.naturalWidth || image.naturalWidth % 6 !== 0) return;
  const available = Math.min(620, image.parentElement.clientWidth);
  if (!available) return;
  const modules = image.naturalWidth / 6;
  image.style.width = `${modules * Math.max(1, Math.floor(available / modules))}px`;
}
for (const id of ["mobileIdentityQR", "gatewayQR"]) $(id).addEventListener("load", () => fitConnectionQR($(id)));
window.addEventListener("resize", () => {
  for (const id of ["mobileIdentityQR", "gatewayQR"]) fitConnectionQR($(id));
});

let mobileQRSerial = 0;
let mobileQRTimer = null;
function hideMobileIdentity() {
  mobileQRSerial++;
  clearTimeout(mobileQRTimer);
  $("mobileIdentityQR").removeAttribute("src");
  $("mobileIdentityInfo").textContent = "";
  $("mobileIdentityResult").hidden = true;
  $("gatewayQR").removeAttribute("src");
  $("gatewayQRResult").hidden = true;
}
async function createMobileIdentity(event) {
  event.preventDefault();
  hideMobileIdentity();
  const serial = mobileQRSerial;
  const button = $("createMobileIdentity");
  button.disabled = true;
  $("mobileIdentityError").textContent = "";
  try {
    if (settingsState?.server?.public_url && $("publicUrl").value.trim().replace(/\/$/, "") !== settingsState.server.public_url.replace(/\/$/, "")) throw new Error(tr("Сначала сохраните адрес прямого подключения"));
    const result = await request("/mobile-identity", {
      method: "POST", cache: "no-store",
      body: JSON.stringify({}),
    });
    if (serial !== mobileQRSerial || document.hidden) return;
    $("mobileIdentityQR").src = result.qr_image;
    $("mobileIdentityInfo").textContent = tr("{0} · Сертификат действует до {1}", result.server_url, new Date(result.expires_at).toLocaleDateString((globalThis.SecretaryI18n?.locale || "ru-RU")));
    $("mobileIdentityResult").hidden = false;
    mobileQRTimer = setTimeout(hideMobileIdentity, 120_000);
  } catch (error) {
    if (serial === mobileQRSerial) $("mobileIdentityError").textContent = error.message;
  } finally { button.disabled = false; }
}
$("mobileIdentityForm").addEventListener("submit", createMobileIdentity);
$("hideMobileIdentity").addEventListener("click", hideMobileIdentity);
window.addEventListener("pagehide", hideMobileIdentity);
document.addEventListener("visibilitychange", () => { if (document.hidden) hideMobileIdentity(); });

document.querySelectorAll(".tab[data-panel]").forEach((tab) => tab.addEventListener("click", () => {
  hideMobileIdentity();
  document.querySelectorAll(".tab[data-panel], .panel").forEach((node) => node.classList.remove("active"));
  tab.classList.add("active"); $(tab.dataset.panel).classList.add("active");
  document.body.classList.toggle("workflow-settings", tab.dataset.panel === "workflows");
  if (tab.dataset.panel === "mobile" || tab.dataset.panel === "proxy") loadGateway();
  if (tab.dataset.panel === "plugins") loadPlugins();
  if (tab.dataset.panel === "analysisConfig") scheduleLLMModels(0);
  if (tab.dataset.panel === "logs") startLogs();
  else stopLogs();
}));
$("pluginUploadForm").addEventListener("submit", uploadPlugin);
$("pluginList").addEventListener("click", pluginAction);
window.addEventListener("message", event => {
  const data = event.data;
  if (event.source !== window || event.origin !== location.origin ||
      data?.channel !== "improver-plugin-auth-v1" || data.from !== "desktop" ||
      data.transport !== "desktop") return;
  if (data.action === "ready") { pluginAuthAvailable = true; renderSources(); if (typeof pluginSourceWizard !== "undefined" && pluginSourceWizard) { capturePluginWizardFields(); renderPluginSourceWizard(); } return; }
  if (!pluginAuthRequestId || data.flowId !== pluginAuthRequestId) return;
  if (data.action === "complete") {
    pluginAuthRequestId = null;
    void loadSources().then(() => {
      if (!pluginSourceWizard) return;
      pluginSourceWizard.authPending = false;
      setPluginSourceWizardBusy(pluginSourceWizard, false);
      renderPluginSourceWizard();
      const plugin = pluginsState.find(item => item.id === pluginSourceWizard.id);
      if (!plugin?.auth_configured) {
        $("pluginSourceWizardError").textContent = tr("Вход завершён, но данные авторизации не сохранились. Повторите вход.");
        $("pluginSourceWizardError").hidden = false;
      } else {
        const step = pluginWizardSteps(plugin, pluginSourceWizard.values)[pluginSourceWizard.index];
        if (step?.auth_flow && !pluginSourceWizard.busy) $("pluginSourceWizardForm").requestSubmit();
      }
    }).catch(error => {
      if (!pluginSourceWizard) return;
      pluginSourceWizard.authPending = false;
      setPluginSourceWizardBusy(pluginSourceWizard, false);
      $("pluginSourceWizardError").textContent = error.message;
      $("pluginSourceWizardError").hidden = false;
    });
  }
  else if (data.action === "cancelled" || data.action === "error") {
    pluginAuthRequestId = null;
    if (pluginSourceWizard) {
      pluginSourceWizard.authPending = false;
      setPluginSourceWizardBusy(pluginSourceWizard, false);
    }
    if (data.action === "error") toast(data.message || tr("Не удалось войти в плагин"), true);
    renderSources();
    if (pluginSourceWizard) renderPluginSourceWizard();
    if (data.action === "error" && pluginSourceWizard) {
      $("pluginSourceWizardError").textContent = data.message || tr("Не удалось войти в плагин");
      $("pluginSourceWizardError").hidden = false;
    }
  }
});
window.postMessage({ channel: "improver-plugin-auth-v1", from: "admin", action: "ping" }, location.origin);
document.querySelectorAll(".save-settings").forEach((button) => button.addEventListener("click", saveSettings));
$("dataSourceType").addEventListener("change", setDataSourceMode);
$("dataSourceForm").addEventListener("submit", connectDataSource);
$("dataSourceDialog").addEventListener("cancel", event => { if ($("dataSourceForm").dataset.saving) event.preventDefault(); });
for (const id of ["closeDataSourceDialog", "cancelDataSourceDialog"]) $(id).addEventListener("click", () => $("dataSourceDialog").close());
$("dataAddAdapter").addEventListener("click", () => {
  const selected = selectedDataSource();
  $("dataSourceDialog").close();
  openAdapterDialog();
  if (selected) {
    const type = selected.capability.adapter_type ? `type:${selected.capability.adapter_type}` : `capability:${selected.capability.id}`;
    const option = [...$("adapterType").options].find(o => o.dataset.packageId === selected.plugin.id && o.dataset.adapterType === type);
    if (option) $("adapterType").value = option.value;
  }
});
$("addAdapter").addEventListener("click", openAdapterDialog);
$("adapterDialog").addEventListener("cancel", event => { if ($("adapterForm").dataset.saving) event.preventDefault(); });
$("closeAdapterDialog").addEventListener("click", () => $("adapterDialog").close());
$("cancelAdapterDialog").addEventListener("click", () => $("adapterDialog").close());
$("adapterForm").addEventListener("submit", createAdapter);
$("adapterList").addEventListener("click", pluginAction);
$("addSource").addEventListener("click", () => openSourceDialog());
$("closeDialog").addEventListener("click", () => $("sourceDialog").close());
$("cancelDialog").addEventListener("click", () => $("sourceDialog").close());
$("sourceType").addEventListener("change", (event) => {
  sourceLinkCheckSerial++;
  if (selectedPluginCapability()) {
    setSourceDialogMode();
    setSourceFormError();
    return;
  }
  sourceLinkDrafts[sourceLinkType] = $("sourceLinkPatterns").value;
  sourceLinkType = event.target.value;
  $("sourceLinkPatterns").value = sourceLinkDrafts[sourceLinkType] ?? defaultSourceLinkPatterns(sourceLinkType).join("\n");
  $("sourceLinkRules").open = Boolean($("sourceLinkPatterns").value);
  $("sourceLinkTestResult").textContent = "";
  setSourceFormError();
  $("sourceFields").innerHTML = sourceFields(sourceLinkType);
  setSourceDialogMode();
});
$("sourceForm").addEventListener("input", () => setSourceFormError());
$("sourceForm").addEventListener("submit", saveSource);
$("sourceLinkTest").addEventListener("click", testSourceLink);
$("sourceLinkPatterns").addEventListener("input", () => { sourceLinkCheckSerial++; $("sourceLinkTestResult").textContent = ""; });
$("sourceLinkTestUrl").addEventListener("input", () => { sourceLinkCheckSerial++; $("sourceLinkTestResult").textContent = ""; });
$("sourceLinkExample").addEventListener("click", () => {
  sourceLinkCheckSerial++;
  $("sourceLinkPatterns").value = MTS_LINK_DEFAULT_PATTERN;
  $("sourceLinkTestResult").textContent = tr("Пример добавлен. Проверьте ссылку и сохраните источник.");
});
$("sourceList").addEventListener("click", sourceAction);
$("sourceList").addEventListener("click", pluginAction);
$("tagCreateForm").addEventListener("submit", createTag);
$("tagList").addEventListener("click", tagAction);
registerModelContextTools();

request("/settings").then(populateSettings).catch((error) => toast(error.message, true));
loadTemporaryCorrections().catch((error) => toast(error.message, true));
loadSources();
loadTags();
loadStatus();


async function saveDirectSettings(event) {
  event.preventDefault();
  try {
    if (!settingsState) throw new Error(tr("Настройки ещё не загружены"));
    const url = new URL($("publicUrl").value.trim());
    if (url.protocol !== "https:" || url.username || url.password || (url.pathname !== "/" && url.pathname !== "") || url.search || url.hash) throw new Error(tr("Укажите HTTPS-адрес без пути и параметров"));
    const result = await request("/settings", { method: "PUT", body: JSON.stringify({
      settings: { server: { public_url: url.origin } },
      firebase_credentials_json: $("firebaseJson").value.trim() || null,
    }) });
    $("firebaseJson").value = "";
    settingsState.server.public_url = result.settings.server.public_url;
    $("publicUrl").value = result.settings.server.public_url;
    $("firebaseState").textContent = result.firebase_configured ? tr("Ключ настроен") : tr("Ключ не настроен");
    $("firebaseState").classList.toggle("ok", result.firebase_configured);
    hideMobileIdentity();
    toast(tr("Настройки прямого подключения сохранены"));
    document.dispatchEvent(new CustomEvent("secretary:widget-saved", { detail: { id: "connection" } }));
  } catch (error) { toast(error.message, true); }
}
$("directSettingsForm").addEventListener("submit", saveDirectSettings);
let gatewayState = null;
let gatewayBusy = false;
function renderGateway(state) {
  const previous = gatewayState;
  if (previous && previous.installation_id !== state.installation_id) hideMobileIdentity();
  gatewayState = state;
  const labels = { not_configured: tr("Шлюз не настроен"), enrollment_incomplete: tr("Регистрация не завершена"), paused: tr("Доступ приостановлен"), reconnecting: tr("Подключение к шлюзу…"), connected: tr("Сервер подключён к шлюзу") };
  $("gatewayStatus").textContent = labels[state.state] || tr("Состояние неизвестно");
  $("gatewayUID").value = state.installation_id || "";
  // Polling must not overwrite an address the user is editing.
  if (state.gateway && (!previous || previous.gateway !== state.gateway)) $("gatewayAddress").value = state.gateway;
  if (!previous || previous.proxy_url !== state.proxy_url) $("gatewayProxyURL").value = state.proxy_url || "";
	if (!previous || previous.proxy_auth_mode !== state.proxy_auth_mode) $("gatewayProxyAuthMode").value = state.proxy_auth_mode || (state.proxy_username ? "basic" : "none");
  if (!previous || previous.proxy_username !== state.proxy_username) $("gatewayProxyUsername").value = state.proxy_username || "";
  $("gatewayProxyPasswordState").textContent = state.proxy_password_set ? tr("Пароль прокси сохранён") : tr("Пароль прокси не задан");
  const ready = Boolean(state.qr_available);
  const incomplete = state.state === "enrollment_incomplete";
  $("gatewayToggle").hidden = !ready;
  $("gatewayToggle").textContent = state.enabled ? tr("Приостановить доступ") : tr("Возобновить доступ");
  $("gatewayShowQR").disabled = gatewayBusy || !ready;
  $("gatewayDesktopCreate").disabled = gatewayBusy || !ready;
  $("gatewayReregister").hidden = !ready && !incomplete;
  $("gatewayRecovery").hidden = !ready && !incomplete;
  $("gatewayEnroll").hidden = ready || incomplete;
  $("gatewayEnroll").disabled = gatewayBusy || !state.installation_id;
  $("gatewayAddress").disabled = gatewayBusy;
  for (const id of ["gatewayProxyURL", "gatewayProxyAuthMode", "gatewayProxyUsername", "gatewayProxyPassword", "gatewayProxyClearPassword"]) $(id).disabled = gatewayBusy;
  for (const id of ["gatewayToggle", "gatewayReregister"]) $(id).disabled = gatewayBusy;
}
let gatewayLoadSerial = 0;
async function loadGateway() {
  if (gatewayBusy) return;
  const serial = ++gatewayLoadSerial;
  try {
    const state = await request("/gateway", { cache: "no-store" });
    if (serial === gatewayLoadSerial && !gatewayBusy) {
      renderGateway(state);
      if (state.qr_available) await loadDesktopClients();
    }
  } catch (error) {
    if (serial === gatewayLoadSerial) ($("proxy").classList.contains("active") ? $("gatewayProxyError") : $("gatewayError")).textContent = error.message;
  }
}
async function gatewayAction(path, body, method = "POST") {
  if (gatewayBusy) return;
  gatewayBusy = true;
  ++gatewayLoadSerial;
  hideMobileIdentity();
  const errorNode = path === "/gateway/proxy" ? $("gatewayProxyError") : $("gatewayError");
  errorNode.textContent = "";
  document.querySelectorAll("#gatewayConnection button, #proxy button").forEach(b => { b.disabled = true; });
  $("gatewayAddress").disabled = true;
  for (const id of ["gatewayProxyURL", "gatewayProxyAuthMode", "gatewayProxyUsername", "gatewayProxyPassword", "gatewayProxyClearPassword"]) $(id).disabled = true;
  try {
    renderGateway(await request(path, { method, body: body ? JSON.stringify(body) : undefined }));
    if (path === "/gateway/reregister") toast(tr("Новый UID и сертификаты получены. Подключите устройства по новому QR-коду"));
    document.dispatchEvent(new CustomEvent("secretary:widget-saved", { detail: { id: "connection" } }));
  } catch (error) { errorNode.textContent = error.message; }
  finally {
    gatewayBusy = false;
    document.querySelectorAll("#gatewayConnection button, #proxy button").forEach(b => { b.disabled = false; });
    $("gatewayAddress").disabled = false;
    for (const id of ["gatewayProxyURL", "gatewayProxyAuthMode", "gatewayProxyUsername", "gatewayProxyPassword", "gatewayProxyClearPassword"]) $(id).disabled = false;
    if (gatewayState) renderGateway(gatewayState);
    await loadGateway();
  }
}
$("gatewayProxyForm").addEventListener("submit", async event => {
  event.preventDefault();
  if (!$("gatewayProxyForm").reportValidity()) return;
  await gatewayAction("/gateway/proxy", {
    proxy_url: $("gatewayProxyURL").value.trim(),
    proxy_auth_mode: $("gatewayProxyAuthMode").value,
    proxy_username: $("gatewayProxyAuthMode").value === "none" ? "" : $("gatewayProxyUsername").value.trim(),
    proxy_password: $("gatewayProxyAuthMode").value === "none" ? "" : $("gatewayProxyPassword").value,
    clear_password: $("gatewayProxyAuthMode").value === "none" || $("gatewayProxyClearPassword").checked,
  }, "PUT");
  $("gatewayProxyPassword").value = "";
  $("gatewayProxyClearPassword").checked = false;
});
$("gatewayReregister").addEventListener("click", () => {
  if ($("gatewayForm").reportValidity()) gatewayAction("/gateway/reregister", { gateway: $("gatewayAddress").value.trim() });
});
$("gatewayToggle").addEventListener("click", () => gatewayAction("/gateway", { enabled: !gatewayState.enabled }, "PUT"));
$("gatewayForm").addEventListener("submit", event => {
  event.preventDefault();
  if (gatewayState?.qr_available || gatewayState?.state === "enrollment_incomplete") return;
  gatewayAction("/gateway/enroll", { gateway: $("gatewayAddress").value.trim() });
});
$("gatewayShowQR").addEventListener("click", async () => {
  hideMobileIdentity();
  const serial = mobileQRSerial;
  try {
    const result = await request("/gateway/qr", { method: "POST", cache: "no-store" });
    if (serial !== mobileQRSerial) return;
    $("gatewayQR").src = result.qr_image;
    $("gatewayQRResult").hidden = false;
    mobileQRTimer = setTimeout(hideMobileIdentity, 120000);
  } catch (error) { $("gatewayError").textContent = error.message; }
});
async function loadDesktopClients() {
  const container = $("gatewayDesktopClients");
  try {
    const result = await request("/gateway/desktop", { cache: "no-store" });
    container.replaceChildren(...(result.clients || []).map(client => {
      const row = document.createElement("div");
      row.className = "connection-qr-actions";
      const label = document.createElement("span");
      label.textContent = `${client.id} · ${client.revoked ? tr("Доступ отозван") : tr("Подключён")}`;
      row.append(label);
      if (!client.revoked) {
        const button = document.createElement("button");
        button.type = "button";
        button.className = "secondary";
        button.textContent = tr("Отозвать доступ");
        button.addEventListener("click", async () => {
          try {
            await request(`/gateway/desktop/${encodeURIComponent(client.id)}/revoke`, { method: "POST" });
            await loadDesktopClients();
          } catch (error) { $("gatewayError").textContent = error.message; }
        });
        row.append(button);
      }
      return row;
    }));
  } catch (error) { container.textContent = error.message; }
}
$("gatewayDesktopCreate").addEventListener("click", async () => {
  try {
    const result = await request("/gateway/desktop", { method: "POST", cache: "no-store" });
    const bundle = result.connection_file;
    const blob = new Blob([JSON.stringify(bundle)], { type: "application/json" });
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = `AI-Secretary-${bundle.id}.secretary-connection`;
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 60000);
    await loadDesktopClients();
  } catch (error) { $("gatewayError").textContent = error.message; }
});
$("gatewayHideQR").addEventListener("click", hideMobileIdentity);
const connectionTabs = [...document.querySelectorAll("[data-connection]")];
connectionTabs.forEach((tab, index) => {
  tab.addEventListener("click", () => {
    hideMobileIdentity();
    connectionTabs.forEach(item => {
      const selected = item === tab;
      item.setAttribute("aria-selected", String(selected)); item.tabIndex = selected ? 0 : -1;
      $(item.getAttribute("aria-controls")).hidden = !selected;
    });
    if (tab.dataset.connection === "gateway") loadGateway();
  });
  tab.addEventListener("keydown", event => {
    if (!["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return;
    event.preventDefault();
    const next = event.key === "Home" ? 0 : event.key === "End" ? connectionTabs.length - 1 : (index + (event.key === "ArrowRight" ? 1 : -1) + connectionTabs.length) % connectionTabs.length;
    connectionTabs[next].focus(); connectionTabs[next].click();
  });
});
setInterval(() => { if (!document.hidden && ($("proxy").classList.contains("active") || ($("mobile").classList.contains("active") && !$("gatewayConnection").hidden))) loadGateway(); }, 10000);
setInterval(() => { if (!document.hidden && $("plugins").classList.contains("active")) loadPlugins(); }, 5000);

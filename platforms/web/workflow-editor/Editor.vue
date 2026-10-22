<script setup>
import {
  ref,
  computed,
  onMounted,
  onBeforeUnmount,
  nextTick,
  watch,
} from "vue";
import { VueFlow, useVueFlow } from "@vue-flow/core";
import { Background } from "@vue-flow/background";
import { Controls } from "@vue-flow/controls";
import CanvasNode from "./n8n/CanvasNodeDefault.vue";
import CanvasArrowHeadMarker from "./n8n/CanvasArrowHeadMarker.vue";
import WorkflowEdge from "./WorkflowEdge.vue";
import { readWorkflowChatStream } from "./prompt-chat.mjs";
const t = globalThis.SecretaryI18n?.t || ((s) => s);
const list = ref([]),
  components = ref([]),
  optionalTargets = ref([]),
  definition = ref(null),
  graph = ref(null),
  run = ref(null),
  selected = ref(""),
  error = ref(""),
  busy = ref(false),
  saved = ref(""),
  search = ref(""),
  inputType = ref(""),
  inputs = ref([]),
  picker = ref(false),
  chosen = ref(null),
  startNode = ref(""),
  catalogSearch = ref(""),
  inspectorTab = ref("parameters"),
  parameterText = ref("{}"),
  historyIndex = ref(null),
  requesting = ref(false);
const mergeChoices = ref({}),
  deletePrompt = ref(false);
const promptOpen = ref(false),
  promptText = ref(""),
  promptProposal = ref(null),
  promptLoading = ref(false),
  promptApplying = ref(false),
  promptMessages = ref([]),
  promptLog = ref(null),
  promptReceived = ref(0),
  promptFollow = ref(true),
  promptStatus = ref("");
let promptController, promptBase, promptGraph, promptGraphBase;
const importInput = ref(null);
const importPackage = ref(null),
  importReport = ref(null),
  importMapping = ref({ plugins: {}, bindings: {} });
const singleStep = ref(false),
  singleInput = ref("{}"),
  runChoice = ref(""),
  effectOutput = ref("{}");
const { fitView, setViewport, getViewport } = useVueFlow();
let pollTimer,
  searchTimer,
  saveTimer,
  sessionTimer,
  undo = [],
  redo = [],
  restoring = false,
  savePending = Promise.resolve(),
  booted = false;
const states = {
  WAITING_EFFECT: "Ожидает проверки внешнего действия",
  WAITING_CHILDREN: "Ожидает дочерние процессы",
  STARTED: "Запуск",
  REVIEW_EDIT: "Контекст отредактирован",
  REVIEW_DECISION: "Решение пользователя",
  TRANSITION: "Переход",
  NATIVE_DECISION: "Решение из карточки",
  ERROR_HANDLED: "Ошибка обработана",
  PENDING: "В очереди",
  BLOCKED: "Ожидает предшественников",
  RUNNING: "Выполняется",
  RETRY: "Повтор",
  WAITING_REVIEW: "Ожидает Review",
  WAITING_TIME: "Ожидает времени",
  WAITING_MAIL: "Ожидает отправки письма",
  OPTIONAL_SKIPPED: "Опциональный компонент пропущен",
  MAIL_QUEUED: "Письмо в очереди",
  MAIL_DISPATCHING: "Отправка письма",
  MAIL_SENT: "Письмо отправлено",
  MAIL_UNKNOWN: "Исход отправки неизвестен",
  MAIL_FAILED: "Ошибка отправки",
  MAIL_SENT_AFTER_CANCEL: "Письмо отправлено после отмены",
  WAITING_PLUGIN: "Ожидает плагин",
  WAITING: "Ожидание",
  COMPLETED: "Завершено",
  SKIPPED: "Пропущено",
  FAILED: "Ошибка",
  CANCELLED: "Отменено",
  REJECTED: "Отклонено",
};
const label = (s) => t(states[s] || s || "");
async function api(path, options = {}) {
	await globalThis.SecretaryI18n?.ready;
  const r = await fetch("/api/v1/" + path, {
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  let data;
  try {
    data = await r.json();
  } catch {
    data = {};
  }
  if (!r.ok) throw Error(data.detail || `${r.status}`);
  return data;
}
async function attempt(fn) {
  error.value = "";
  try {
    return await fn();
  } catch (e) {
    error.value = e.message;
  }
}
const catalog = computed(() =>
  components.value.filter(
    (c) =>
      !c.hidden &&
      (!catalogSearch.value ||
        `${c.name} ${c.source_label || ""} ${c.id}`
          .toLowerCase()
          .includes(catalogSearch.value.toLowerCase())),
  ),
);
const confluenceSources = computed(() =>
  components.value.filter(
    (c) =>
      c.package_id === "confluence_resources" && c.id.endsWith(":publish_page"),
  ),
);
const componentMap = computed(() =>
  Object.fromEntries(components.value.map((c) => [c.id, c])),
);
const currentNode = computed(() =>
  graph.value?.nodes.find((n) => n.id === selected.value),
);
const parameterFields = computed(() =>
  Object.entries(
    componentMap.value[currentNode.value?.type]?.parameters_schema
      ?.properties || {},
  ).filter(
    ([key]) =>
      currentNode.value?.type !== "core.trigger" ||
      !["action", "object_types"].includes(key),
  ),
);
function selectOptionalTarget(index) {
  const target = optionalTargets.value[Number(index)];
  if (!target) return;
  remember();
  const { package_id, capability_id, component_id, component_version } = target;
  Object.assign(currentNode.value.parameters, {
    package_id,
    capability_id,
    component_id,
    component_version,
  });
  currentNode.value.parameters.config ||= {};
  parameterText.value = pretty(currentNode.value.parameters);
  changed();
}
const actionOperators = [
  ["equals", "Равно"],
  ["not_equals", "Не равно"],
  ["contains", "Содержит"],
  ["not_contains", "Не содержит"],
  ["starts_with", "Начинается с"],
  ["ends_with", "Заканчивается на"],
  ["matches", "Соответствует шаблону (regex)"],
  ["exists", "Задано"],
  ["not_exists", "Не задано"],
  ["greater", "Больше"],
  ["greater_or_equal", "Больше или равно"],
  ["less", "Меньше"],
  ["less_or_equal", "Меньше или равно"],
  ["in", "В списке (JSON)"],
  ["not_in", "Не в списке (JSON)"],
  ["is_me", "Это я"],
];
function actionChanged() {
  parameterText.value = pretty(currentNode.value.parameters);
  changed();
}
function toggleObjectAction(enabled) {
  remember();
  if (enabled)
    currentNode.value.parameters.action = {
      id: "action-" + crypto.randomUUID().slice(0, 8),
      label: currentNode.value.name || "Запустить процесс",
      checks: [],
    };
  else delete currentNode.value.parameters.action;
  actionChanged();
}
function addActionCheck() {
  remember();
  const action = currentNode.value.parameters.action;
  action.checks ||= [];
  action.checks.push({
    path: "title",
    operator: "contains",
    value: "",
    ignore_case: true,
  });
  actionChanged();
}
function removeActionCheck(index) {
  remember();
  currentNode.value.parameters.action.checks.splice(index, 1);
  actionChanged();
}
function setCheckValue(check, text) {
  attempt(() => {
    remember();
    if (
      ["in", "not_in"].includes(check.operator) ||
      typeof check.value === "object"
    )
      check.value = JSON.parse(text);
    else if (typeof check.value === "number") {
      const value = Number(text);
      if (!text.trim() || !Number.isFinite(value)) throw Error("Укажите число");
      check.value = value;
    } else if (typeof check.value === "boolean") {
      if (!["true", "false"].includes(text))
        throw Error("Укажите true или false");
      check.value = text === "true";
    } else check.value = text;
    actionChanged();
  });
}
function setCheckType(check, type) {
  remember();
  check.value = { string: "", number: 0, boolean: false, object: [] }[type];
  actionChanged();
}
function parameterValue(key, schema) {
  const v = currentNode.value.parameters[key];
  return schema.type === "string" ? v || "" : pretty(v);
}
function editParameter(key, schema, value) {
  attempt(() => {
    remember();
    let parsed = value;
    if (schema.type === "boolean") parsed = value;
    else if (schema.type === "number" || schema.type === "integer")
      parsed = Number(value);
    else if (schema.type !== "string") parsed = JSON.parse(value);
    currentNode.value.parameters[key] = parsed;
    if (key === "object_type") delete currentNode.value.parameters.object_types;
    parameterText.value = pretty(currentNode.value.parameters);
    changed();
  });
}
const currentStep = computed(() =>
  run.value?.steps.find((s) => s.node_id === selected.value),
);
const currentHistory = computed(() =>
  historyIndex.value === null ? null : run.value?.history[historyIndex.value],
);
const starts = computed(
  () => graph.value?.nodes.filter((n) => n.type === "core.trigger") || [],
);
function outputsFor(n) {
  if (!n || n.type === "core.finish") return [];
  const outputs = [...(componentMap.value[n.type]?.outputs || ["Далее"])];
  if ((n.settings?.on_error || n.parameters?.on_error) === "branch")
    outputs.push("Ошибка");
  return outputs;
}
function stepName(id) {
  return graph.value?.nodes.find((n) => n.id === id)?.name || id;
}
function setting(key, value) {
  if (run.value) return;
  remember();
  (currentNode.value.settings ??= {})[key] = value;
  changed();
}
const canvasNodes = computed(
  () =>
    graph.value?.nodes.map((n) => {
      const step = run.value?.steps.find((s) => s.node_id === n.id),
        c = componentMap.value[n.type] || n.component_snapshot || {};
      return {
        id: n.id,
        type: "workflow",
        position: { x: n.position[0], y: n.position[1] },
        data: {
          label: n.name,
          component: n.type,
          icon: c.icon,
          outputs: outputsFor(n),
          state: step?.state,
          stateLabel: label(step?.state),
          error: step?.error,
          subtitle: c.name || n.type,
        },
        selected: n.id === selected.value,
        draggable: !run.value,
      };
    }) || [],
);
const canvasEdges = computed(() => {
  const edges = [];
  for (const [source, types] of Object.entries(graph.value?.connections || {}))
    for (const [index, port] of (types.main || []).entries())
      for (const target of port) {
        const traversed = run.value?.history.some(
          (h) =>
            h.kind === "transition" &&
            h.data.from === source &&
            h.data.to === target.node,
        );
        edges.push({
          id: `${source}:${index}:${target.node}`,
          type: "workflow",
          source,
          target: target.node,
          sourceHandle: String(index),
          data: {
            traversed,
            label: outputsFor(graph.value.nodes.find((n) => n.id === source))[
              index
            ],
          },
        });
      }
  return edges;
});
const traceData = computed(
  () =>
    currentHistory.value?.data || {
      input: currentStep.value?.input,
      output: currentStep.value?.output,
      changes: run.value?.history
        .filter((h) => h.step_id === currentStep.value?.id)
        .flatMap((h) => h.data.changes || []),
    },
);
const pretty = (v) => JSON.stringify(v ?? null, null, 2);
const clone = (v) => JSON.parse(JSON.stringify(v));
function activate() {
  const tab = document.querySelector('[data-panel="workflows"]');
  if (tab) tab.click();
  document.body.classList.add("workflow-settings");
}
function sessionBody() {
  return JSON.stringify({
    definition_id: definition.value?.id || null,
    run_id: run.value?.id || null,
    view: {
      debug: !!run.value,
      node: selected.value,
      inspector: inspectorTab.value,
      viewport: getViewport(),
    },
  });
}
function flushSession() {
  if (booted)
    fetch("/api/v1/admin/workflow-session", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      credentials: "same-origin",
      body: sessionBody(),
      keepalive: true,
    }).catch(() => {});
}
function persistSession() {
  if (!booted) return;
  clearTimeout(sessionTimer);
  sessionTimer = setTimeout(
    () =>
      api("admin/workflow-session", {
        method: "PUT",
        body: sessionBody(),
      }).catch((e) => (error.value = e.message)),
    250,
  );
}
async function loadList() {
  const [defs, catalog] = await Promise.all([
    api("admin/workflows"),
    api("admin/workflow-components"),
  ]);
  list.value = defs.items;
  components.value = catalog.items;
  optionalTargets.value = catalog.optional_targets || [];
}
async function open(id, runID = null, view = {}) {
  closePrompt(true);
  await attempt(async () => {
    definition.value = await api(`admin/workflows/${encodeURIComponent(id)}`);
    mergeChoices.value = {};
    deletePrompt.value = false;
    run.value = runID ? await api(`admin/workflow-runs/${runID}`) : null;
    graph.value = clone(run.value?.graph || definition.value.draft);
    selected.value = view.node || "";
    inspectorTab.value = view.inspector || "parameters";
    historyIndex.value = null;
    undo = [];
    redo = [];
    await nextTick();
    if (view.viewport) setViewport(view.viewport);
    else fitView({ padding: 0.2 });
    persistSession();
  });
}
function remember() {
  if (restoring || run.value) return;
  undo.push(JSON.stringify(graph.value));
  if (undo.length > 50) undo.shift();
  redo = [];
}
function changed() {
  saved.value = "";
  clearTimeout(saveTimer);
  saveTimer = setTimeout(() => save(false), 600);
}
async function save(explicit = true) {
  if (!definition.value || run.value) return;
  const id = definition.value.id,
    snapshot = clone(graph.value);
  savePending = savePending
    .catch(() => {})
    .then(async () => {
      const d = definition.value;
      if (!d || d.id !== id) return;
      const result = await api(`admin/workflows/${encodeURIComponent(id)}`, {
        method: "PUT",
        body: JSON.stringify({
          name: d.name,
          description: d.description,
          enabled: d.enabled,
          revision: d.draft_revision,
          graph: snapshot,
        }),
      });
      if (definition.value?.id === id) {
        definition.value.draft_revision = result.draft_revision;
        definition.value.pending_update = result.pending_update;
        saved.value = t("Сохранено");
      }
    });
  try {
    await savePending;
  } catch (e) {
    error.value = e.message;
    if (explicit) throw e;
  }
}
watch(promptOpen, async () => {
  await nextTick();
  requestAnimationFrame(() =>
    requestAnimationFrame(() => {
      if (definition.value) fitView({ padding: 0.2 });
    }),
  );
});
function cancelPrompt() {
  promptController?.abort();
  promptController = null;
  promptLoading.value = false;
  for (const message of promptMessages.value) {
    if (message.state === "pending") {
      message.state = "cancelled";
      message.content = "Запрос отменён";
    }
  }
}
function newPromptChat() {
  cancelPrompt();
  promptText.value = "";
  promptProposal.value = null;
  promptBase = promptGraph = promptGraphBase = null;
  promptMessages.value = [];
  promptFollow.value = true;
  promptReceived.value = 0;
  promptStatus.value = "";
}
function closePrompt(reset = false) {
  cancelPrompt();
  promptOpen.value = false;
  if (reset) newPromptChat();
}
async function scrollPrompt() {
  await nextTick();
  const log = promptLog.value;
  if (log && promptFollow.value) log.scrollTop = log.scrollHeight;
}
function promptIsCurrent(base) {
  return (
    base &&
    !run.value &&
    definition.value?.id === base.id &&
    definition.value.draft_revision === base.revision &&
    JSON.stringify(graph.value) === base.graph
  );
}
async function generatePrompt() {
  const text = promptText.value.trim();
  if (!text || promptLoading.value || busy.value) return;
  const history = promptMessages.value
    .filter((m) => m.role === "user" || m.state === "complete")
    .map((m) => ({ role: m.role, content: m.content }));
  if (history.length > 40) {
    error.value = "Диалог слишком длинный. Начните новый диалог.";
    return;
  }
  const proposedGraph =
    promptGraphBase === JSON.stringify(graph.value) ? promptGraph : null;
  const controller = new AbortController();
  promptController = controller;
  promptLoading.value = true;
  promptProposal.value = null;
  promptText.value = "";
  promptReceived.value = 0;
  promptStatus.value = "Подключаюсь к модели…";
  promptFollow.value = true;
  promptMessages.value.push(
    { role: "user", content: text, state: "complete" },
    { role: "assistant", content: "", state: "pending" },
  );
  const message = promptMessages.value.at(-1);
  scrollPrompt();
  error.value = "";
  try {
    clearTimeout(saveTimer);
    await save();
    if (controller.signal.aborted) return;
    const base = {
      id: definition.value.id,
      revision: definition.value.draft_revision,
      graph: JSON.stringify(graph.value),
    };
    const response = await fetch(
      `/api/v1/admin/workflows/${encodeURIComponent(base.id)}/prompt/stream`,
      {
        method: "POST",
        credentials: "same-origin",
        signal: controller.signal,
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          prompt: text,
          history,
          proposal: proposedGraph,
          revision: base.revision,
        }),
      },
    );
    const result = await readWorkflowChatStream(response, (event) => {
      if (controller.signal.aborted) return;
      if (event.type === "status") promptStatus.value = event.message;
      if (event.type === "progress") {
        message.content = event.text;
        promptReceived.value = event.received_chars;
        promptStatus.value = "Формирую предложение…";
        scrollPrompt();
      }
    });
    if (controller.signal.aborted) return;
    if (!promptIsCurrent(base))
      throw new Error(
        "Черновик изменился. Отправьте сообщение ещё раз для новой версии.",
      );
    promptBase = base;
    promptProposal.value = result;
    if (result.graph) {
      promptGraph = result.graph;
      promptGraphBase = base.graph;
    }
    if (result.ready) {
      promptStatus.value = "Сохраняю изменения процесса…";
      await applyPrompt();
      message.content = [
        `Процесс «${definition.value.name}» обновлён. Изменения сохранены в черновике.`,
        result.applied_summary,
      ]
        .filter(Boolean)
        .join("\n\n");
    } else {
      message.content = [result.summary, ...result.questions, ...result.issues]
        .filter(Boolean)
        .join("\n\n");
    }
    message.state = "complete";
    scrollPrompt();
  } catch (e) {
    if (!controller.signal.aborted) {
      message.content = e.message;
      message.state = "error";
      scrollPrompt();
    }
  } finally {
    if (promptController === controller) {
      promptLoading.value = false;
      promptController = null;
    }
  }
}
async function applyPrompt() {
  if (!promptProposal.value?.ready || !promptIsCurrent(promptBase))
    throw new Error("Черновик изменился. Повторите запрос для новой версии.");
  const proposal = promptProposal.value,
    base = promptBase;
  busy.value = true;
  promptApplying.value = true;
  try {
    const current = await api(`admin/workflows/${encodeURIComponent(base.id)}`);
    if (!promptIsCurrent(base) || current.draft_revision !== base.revision)
      throw new Error("Черновик изменился. Повторите запрос для новой версии.");
    const previous = clone(graph.value),
      previousUndo = [...undo],
      previousRedo = [...redo];
    clearTimeout(saveTimer);
    remember();
    graph.value = clone(proposal.graph);
    selected.value = "";
    const applying = JSON.stringify(graph.value);
    try {
      await save();
    } catch (e) {
      if (
        definition.value?.id === base.id &&
        JSON.stringify(graph.value) === applying
      ) {
        graph.value = previous;
        undo = previousUndo;
        redo = previousRedo;
      }
      throw e;
    }
    promptGraph = promptGraphBase = null;
    proposal.applied = true;
    await nextTick();
    fitView({ padding: 0.2 });
  } finally {
    busy.value = false;
    promptApplying.value = false;
  }
}
async function refreshMerge() {
  await attempt(async () => {
    clearTimeout(saveTimer);
    await save();
    mergeChoices.value = {};
  });
}
function mergeConflictLabel(conflict) {
  return (
    {
      "/draft/graph": "Граф черновика целиком",
      "/published/graph": "Опубликованный граф целиком",
    }[conflict.path] || conflict.path
  );
}
async function previewMergeSaved() {
  const d = definition.value;
  const preview = await api(
    `admin/workflows/${encodeURIComponent(d.id)}/preview-update`,
    {
      method: "POST",
      body: JSON.stringify({
        revision: d.draft_revision,
        update_id: d.pending_update.id,
        resolutions: mergeChoices.value,
      }),
    },
  );
  definition.value.pending_update = preview;
  return preview;
}
async function previewMerge() {
  await attempt(async () => {
    busy.value = true;
    clearTimeout(saveTimer);
    await save();
    await previewMergeSaved();
  });
  busy.value = false;
}
async function applyMerge() {
  await attempt(async () => {
    busy.value = true;
    clearTimeout(saveTimer);
    await save();
    const preview = await previewMergeSaved();
    if (preview.unresolved > 0) {
      error.value =
        "Выберите версии для всех конфликтов. Если изменились связи между шагами, выберите граф целиком.";
      return;
    }
    const d = definition.value;
    await api(`admin/workflows/${encodeURIComponent(d.id)}/resolve-update`, {
      method: "POST",
      body: JSON.stringify({
        revision: d.draft_revision,
        update_id: d.pending_update.id,
        resolutions: mergeChoices.value,
      }),
    });
    await open(d.id);
  });
  busy.value = false;
}
async function deleteDefinition() {
  await attempt(async () => {
    busy.value = true;
    clearTimeout(saveTimer);
    await savePending.catch(() => {});
    await api(`admin/workflows/${encodeURIComponent(definition.value.id)}`, {
      method: "DELETE",
    });
    definition.value = null;
    graph.value = null;
    run.value = null;
    deletePrompt.value = false;
    persistSession();
    await loadList();
  });
  busy.value = false;
}
async function publish() {
  await attempt(async () => {
    busy.value = true;
    await save();
    const result = await api(`admin/workflows/${definition.value.id}/publish`, {
      method: "POST",
      body: JSON.stringify({ revision: definition.value.draft_revision }),
    });
    definition.value.published_version = result.version;
    saved.value = `${t("Опубликована версия")} ${result.version}`;
  });
  busy.value = false;
}
async function create() {
  await attempt(async () => {
    const d = await api("admin/workflows", {
      method: "POST",
      body: JSON.stringify({ name: t("Новый процесс") }),
    });
    await loadList();
    await open(d.id);
  });
}
async function back() {
  closePrompt(true);
  await attempt(async () => {
    if (!run.value) await save();
    definition.value = null;
    graph.value = null;
    run.value = null;
    persistSession();
    await loadList();
  });
}
function add(c) {
  if (run.value) return;
  remember();
  const n = {
    id: crypto.randomUUID(),
    type: c.id,
    typeVersion: c.version || 1,
    name: c.name,
    position: [
      250 + (graph.value.nodes.length % 4) * 240,
      180 + Math.floor(graph.value.nodes.length / 4) * 170,
    ],
    parameters: {},
  };
  graph.value.nodes.push(n);
  selected.value = n.id;
  changed();
}
function connect(c) {
  if (run.value) return;
  remember();
  const ports = (graph.value.connections[c.source] ??= { main: [] }).main,
    index = Number(c.sourceHandle || 0);
  while (ports.length <= index) ports.push([]);
  if (!ports[index].some((e) => e.node === c.target))
    ports[index].push({ node: c.target, type: "main", index: 0 });
  changed();
}
function removeEdge({ edge }) {
  if (run.value) return;
  remember();
  for (const types of Object.values(graph.value.connections))
    types.main = types.main.map((p) =>
      p.filter(
        (e) =>
          !(
            edge.source ===
              Object.keys(graph.value.connections).find(
                (k) => graph.value.connections[k] === types,
              ) &&
            e.node === edge.target &&
            String(types.main.indexOf(p)) === edge.sourceHandle
          ),
      ),
    );
  changed();
}
function removeNode() {
  if (run.value || !currentNode.value) return;
  remember();
  const id = selected.value;
  graph.value.nodes = graph.value.nodes.filter((n) => n.id !== id);
  delete graph.value.connections[id];
  for (const types of Object.values(graph.value.connections))
    types.main = types.main.map((p) => p.filter((c) => c.node !== id));
  selected.value = "";
  changed();
}
function copyNode() {
  if (run.value || !currentNode.value) return;
  remember();
  const n = clone(currentNode.value);
  n.id = crypto.randomUUID();
  n.name += t(" · копия");
  n.position = [n.position[0] + 40, n.position[1] + 120];
  graph.value.nodes.push(n);
  selected.value = n.id;
  changed();
}
function moveNode({ node }) {
  if (run.value) return;
  remember();
  const n = graph.value.nodes.find((n) => n.id === node.id);
  n.position = [node.position.x, node.position.y];
  changed();
}
function selectNode({ node }) {
  selected.value = node.id;
  historyIndex.value = null;
  parameterText.value = pretty(currentNode.value?.parameters || {});
  persistSession();
}
function applyParameters() {
  attempt(() => {
    const value = JSON.parse(parameterText.value);
    if (!value || Array.isArray(value) || typeof value !== "object")
      throw Error(t("Ожидается объект JSON"));
    remember();
    currentNode.value.parameters = value;
    changed();
  });
}
async function findInputs() {
  requesting.value = true;
  await attempt(async () => {
    const data = await api(
      `admin/workflow-inputs?${new URLSearchParams({ q: search.value, type: inputType.value })}`,
    );
    inputs.value = data.items;
  });
  requesting.value = false;
}
watch([search, inputType], () => {
  clearTimeout(searchTimer);
  searchTimer = setTimeout(findInputs, 250);
});
async function chooseInput() {
  picker.value = true;
  chosen.value = null;
  startNode.value = starts.value[0]?.id || "";
  await findInputs();
}
async function simulate() {
  if (!chosen.value) return;
  busy.value = true;
  await attempt(async () => {
    if (!run.value) await save();
    const result = await api(
      `admin/workflows/${definition.value.id}/simulate`,
      {
        method: "POST",
        body: JSON.stringify({
          graph: graph.value,
          start_node: startNode.value,
          object_type: chosen.value.object_type,
          object_id: chosen.value.id,
          request_id: crypto.randomUUID(),
        }),
      },
    );
    picker.value = false;
    run.value = await api(`admin/workflow-runs/${result.id}`);
    graph.value = clone(run.value.graph);
    inspectorTab.value = "history";
    persistSession();
  });
  busy.value = false;
}
async function refreshRun() {
  if (!run.value) return;
  const id = run.value.id;
  try {
    const next = await api(`admin/workflow-runs/${id}`);
    if (run.value?.id === id) run.value = next;
  } catch (e) {
    error.value = e.message;
  }
}
async function runAction(action) {
  await attempt(async () => {
    await api(`admin/workflow-runs/${run.value.id}/${action}`, {
      method: "POST",
      body: "{}",
    });
    await refreshRun();
  });
}
async function testStep() {
  singleInput.value = pretty({
    date: null,
    source: { id: "application", kind: "manual" },
    sender: null,
    participants: [],
    title: "Проверка шага",
    original: {},
    context: {},
  });
  singleStep.value = true;
}
async function startStep() {
  await attempt(async () => {
    await save();
    const result = await api(
      `admin/workflows/${definition.value.id}/steps/${selected.value}/simulate`,
      {
        method: "POST",
        body: JSON.stringify({ input: JSON.parse(singleInput.value) }),
      },
    );
    singleStep.value = false;
    await open(definition.value.id, result.id, { inspector: "history" });
  });
}
async function resolveEffect(resolution) {
  await attempt(async () => {
    await api(`admin/workflow-steps/${currentStep.value.id}/resolve`, {
      method: "POST",
      body: JSON.stringify({
        resolution,
        ...(resolution === "performed"
          ? { output: JSON.parse(effectOutput.value) }
          : {}),
      }),
    });
    await refreshRun();
  });
}
async function discardSandbox() {
  await attempt(async () => {
    await api(`admin/workflow-runs/${run.value.id}/discard-sandbox`, {
      method: "POST",
      body: JSON.stringify({ include_children: true }),
    });
    await refreshRun();
  });
}
async function leaveDebug() {
  await attempt(async () => {
    const id = definition.value.id;
    await open(id);
    persistSession();
  });
}
function replayUndo(direction) {
  if (run.value) return;
  const source = direction === "undo" ? undo : redo,
    target = direction === "undo" ? redo : undo;
  if (!source.length) return;
  target.push(JSON.stringify(graph.value));
  restoring = true;
  graph.value = JSON.parse(source.pop());
  restoring = false;
  changed();
}
function keyboard(e) {
  if (promptApplying.value) return;
  if (
    !document.getElementById("workflows")?.classList.contains("active") ||
    e.target.closest("input,textarea,select,[contenteditable]")
  )
    return;
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "z") {
    e.preventDefault();
    replayUndo(e.shiftKey ? "redo" : "undo");
  } else if (e.key === "Delete" || e.key === "Backspace") removeNode();
}
async function exportGraph() {
  await attempt(async () => {
    await save();
    const value = await api(`admin/workflows/${definition.value.id}/export`);
    const file = new Blob([pretty(value)], { type: "application/json" }),
      url = URL.createObjectURL(file),
      a = document.createElement("a");
    a.href = url;
    a.download = "workflow.improver.json";
    a.click();
    URL.revokeObjectURL(url);
  });
}
async function checkImport() {
  await attempt(async () => {
    importReport.value = await api("admin/workflow-imports/check", {
      method: "POST",
      body: JSON.stringify({
        package: importPackage.value,
        mapping: importMapping.value,
      }),
    });
    importMapping.value = importReport.value.mapping;
  });
}
async function importGraph(e) {
  await attempt(async () => {
    const file = e.target.files[0];
    if (!file) return;
    if (file.size > 2 * 1024 * 1024) throw Error(t("Слишком большой файл"));
    importPackage.value = JSON.parse(await file.text());
    importMapping.value = { plugins: {}, bindings: {} };
    importReport.value = null;
    await checkImport();
  });
  e.target.value = "";
}
async function confirmImport() {
  await attempt(async () => {
    busy.value = true;
    const created = await api("admin/workflow-imports", {
      method: "POST",
      body: JSON.stringify({
        package: importPackage.value,
        mapping: importMapping.value,
      }),
    });
    importPackage.value = null;
    importReport.value = null;
    await loadList();
    await open(created.id);
  });
  busy.value = false;
}
watch(inspectorTab, persistSession);
watch(currentStep, () => {
  effectOutput.value = pretty(currentStep.value?.input || {});
});
watch(selected, () => {
  parameterText.value = pretty(currentNode.value?.parameters || {});
  persistSession();
});
onMounted(async () => {
  await attempt(async () => {
    await loadList();
    const session = await api("admin/workflow-session");
    booted = true;
    if (session.definition_id && session.run_id) {
      await open(session.definition_id, session.run_id, session.view || {});
      if (session.run_id || location.hash === "#workflows") activate();
    } else if (location.hash === "#workflows") activate();
  });
  window.addEventListener("pagehide", flushSession);
  pollTimer = setInterval(refreshRun, 1500);
  document.addEventListener("keydown", keyboard);
  document
    .querySelector('[data-panel="workflows"]')
    ?.addEventListener("click", () => {
      document.body.classList.add("workflow-settings");
      if (!definition.value) loadList().catch((e) => (error.value = e.message));
    });
});
onBeforeUnmount(() => {
  cancelPrompt();
  window.removeEventListener("pagehide", flushSession);
  clearInterval(pollTimer);
  clearTimeout(searchTimer);
  clearTimeout(saveTimer);
  clearTimeout(sessionTimer);
  document.removeEventListener("keydown", keyboard);
});
</script>
<template>
  <div class="wf-app" :class="{ 'wf-editing': definition }">
    <input
      ref="importInput"
      class="wf-file-input"
      type="file"
      accept=".json,application/json"
      aria-label="Выбрать файл процесса"
      @change="importGraph"
    />
    <div v-if="error" class="wf-error" role="alert">
      {{ error }}<button @click="error = ''" aria-label="Закрыть">×</button>
    </div>
    <template v-if="!definition">
      <header class="wf-list-heading">
        <div>
          <h2>Процессы</h2>
          <p>Процессы обработки событий и действий на объектах</p>
        </div>
        <div class="wf-file-actions">
          <button @click="importInput.click()">Импортировать процесс</button>
          <button class="primary" @click="create">Создать процесс</button>
        </div>
      </header>
      <div class="wf-list">
        <button
          v-for="item in list"
          :key="item.id"
          class="wf-list-item"
          @click="open(item.id)"
        >
          <span
            ><strong>{{ item.name }}</strong
            ><small>{{ item.description }}</small></span
          ><span
            >{{ item.enabled ? "Включён" : "Отключён" }} ·
            {{
              item.published_version
                ? `Версия ${item.published_version}`
                : "Черновик"
            }}<small>{{ item.active_runs }} активных запусков</small
            ><small v-if="item.pending_update"
              >Обновление требует слияния</small
            ></span
          ><span>→</span>
        </button>
      </div>
    </template>
    <template v-else>
      <header class="wf-toolbar">
        <button @click="back" :disabled="promptApplying">← Список</button
        ><input
          v-model="definition.name"
          :disabled="!!run || promptApplying"
          aria-label="Название процесса"
          @change="changed"
        /><label v-if="!run" class="wf-enabled"
          ><input
            type="checkbox"
            v-model="definition.enabled"
            :disabled="definition.fallback || promptApplying"
            @change="changed"
          />Включён</label
        ><small>{{ saved }}</small
        ><select
          v-if="definition.runs?.length"
          v-model="runChoice"
          aria-label="История запусков"
          :disabled="promptApplying"
          @change="
            runChoice &&
            open(definition.id, runChoice, { inspector: 'history' })
          "
        >
          <option value="">История запусков</option>
          <option v-for="r in definition.runs" :key="r.id" :value="r.id">
            {{ r.mode === "simulation" ? "Симуляция" : "Рабочий" }} ·
            {{ label(r.state) }} · {{ new Date(r.created_at).toLocaleString() }}
          </option></select
        ><template v-if="!run"
          ><button @click="save()" :disabled="busy">Сохранить</button
          ><button
            @click="promptOpen ? closePrompt() : (promptOpen = true)"
            :disabled="busy"
          >
            Изменить через LLM</button
          ><button @click="publish" :disabled="busy || promptLoading">
            Опубликовать
          </button></template
        ><button class="primary" @click="chooseInput" :disabled="busy">
          {{ run ? "Новая симуляция" : "Симуляция" }}</button
        ><button
          v-if="
            !run &&
            !definition.builtin &&
            !definition.owner_plugin_id &&
            !definition.deleted_at
          "
          @click="deletePrompt = true"
          :disabled="busy"
        >
          Удалить процесс</button
        ><button v-if="run" @click="leaveDebug">Выйти из отладки</button>
      </header>

      <div
        v-if="deletePrompt"
        class="wf-update-panel"
        role="alertdialog"
        aria-label="Удаление процесса"
      >
        <p>
          Удалить процесс «{{ definition.name }}»? Новые объекты больше не будут
          запускать этот процесс. История сохранится.
        </p>
        <button @click="deleteDefinition" :disabled="busy">Удалить</button>
        <button @click="deletePrompt = false" :disabled="busy">Отмена</button>
      </div>
      <details
        v-if="!run && definition.pending_update"
        class="wf-update-panel"
        open
      >
        <summary>
          Обновление процесса · {{ definition.pending_update.version }}
        </summary>
        <p>
          Выберите версию для конфликтующих изменений. Рабочий процесс остаётся
          прежним до применения слияния; неопубликованные правки сохраняются в
          черновике.
        </p>
        <div
          v-for="conflict in definition.pending_update.conflicts"
          :key="conflict.path"
          class="wf-merge-conflict"
        >
          <strong>{{ mergeConflictLabel(conflict) }}</strong>
          <p
            v-if="conflict.reason.startsWith('invalid_graph:')"
            class="wf-hint"
          >
            Выбранные изменения нарушают структуру графа. Выберите свою версию
            графа целиком или граф из обновления. Остальные настройки процесса
            сохраняются.
          </p>
          <div class="wf-merge-values">
            <div>
              Исходная версия
              <pre>{{ pretty(conflict.base) }}</pre>
            </div>
            <div>
              Ваши изменения
              <pre>{{ pretty(conflict.local) }}</pre>
            </div>
            <div>
              Обновление
              <pre>{{ pretty(conflict.incoming) }}</pre>
            </div>
          </div>
          <select
            v-model="mergeChoices[conflict.path]"
            :disabled="busy"
            @change="previewMerge"
            :aria-label="conflict.path"
          >
            <option :value="undefined">Выберите версию</option>
            <option value="local">Оставить свои изменения</option>
            <option value="incoming">Принять обновление</option>
          </select>
        </div>
        <button @click="refreshMerge" :disabled="busy">
          Обновить сравнение
        </button>
        <p v-if="definition.pending_update.unresolved" class="wf-hint">
          Осталось выбрать: {{ definition.pending_update.unresolved }}
        </p>
        <button
          @click="applyMerge"
          :disabled="busy || definition.pending_update.unresolved > 0"
        >
          Применить слияние
        </button>
      </details>
      <div v-if="run" class="wf-debug-banner">
        <strong
          >{{ run.mode === "simulation" ? "Симуляция" : "Рабочий запуск" }} ·
          {{ label(run.state) }}</strong
        ><span v-if="run.mode === 'simulation'"
          >Рабочие объекты и очереди отправки изолированы от этого
          запуска.</span
        ><a href="/app/#tab=review">Открыть Review ↗</a
        ><button v-if="run.state === 'FAILED'" @click="runAction('resume')">
          Продолжить с ошибочного шага</button
        ><button
          v-if="!['COMPLETED', 'CANCELLED', 'REJECTED'].includes(run.state)"
          @click="runAction('cancel')"
        >
          Остановить
        </button>
      </div>
      <div v-if="run?.mode === 'simulation'" class="wf-simulation-cleanup">
        <button @click="discardSandbox">
          Остановить симуляцию и удалить тестовые данные</button
        ><small>История и снимки шагов сохраняются.</small>
      </div>
      <div
        class="wf-workspace"
        :class="{ 'wf-chat-open': promptOpen && !run }"
        :inert="promptApplying || undefined"
      >
        <aside v-if="!run" class="wf-catalog">
          <h3>Компоненты</h3>
          <input
            v-model="catalogSearch"
            type="search"
            placeholder="Поиск шага"
          /><button v-for="c in catalog" :key="c.id" @click="add(c)">
            <img :src="c.icon" alt="" /><span class="wf-catalog-title"
              >{{ c.name
              }}<small v-if="c.source_label"
                >Источник: {{ c.source_label }}</small
              ></span
            ><span>＋</span>
          </button>
          <div class="wf-file-actions">
            <button @click="exportGraph">Экспорт</button>
            <button @click="importInput.click()">Импорт</button
            ><button @click="replayUndo('undo')">↶</button
            ><button @click="replayUndo('redo')">↷</button>
          </div>
        </aside>
        <div class="wf-canvas">
          <VueFlow
            :nodes="canvasNodes"
            :edges="canvasEdges"
            :min-zoom="0.15"
            :max-zoom="2"
            :nodes-connectable="!run"
            :delete-key-code="null"
            fit-view-on-init
            @connect="connect"
            @node-click="selectNode"
            @node-drag-stop="moveNode"
            @edge-double-click="removeEdge"
            @move-end="persistSession"
          >
            <template #node-workflow="props"
              ><CanvasNode v-bind="props" /></template
            ><template #edge-workflow="props"
              ><WorkflowEdge v-bind="props" /></template
            ><Background pattern-color="#adb7c5" :gap="20" /><Controls
              :show-interactive="false"
            /><CanvasArrowHeadMarker id="workflow-arrow" />
          </VueFlow>
        </div>
        <aside class="wf-inspector">
          <nav>
            <button
              @click="inspectorTab = 'parameters'"
              :class="{ active: inspectorTab === 'parameters' }"
            >
              {{ run ? "Данные шага" : "Свойства" }}</button
            ><button
              v-if="run"
              @click="inspectorTab = 'history'"
              :class="{ active: inspectorTab === 'history' }"
            >
              История</button
            ><button
              v-if="run"
              @click="inspectorTab = 'context'"
              :class="{ active: inspectorTab === 'context' }"
            >
              Контекст
            </button>
          </nav>
          <template v-if="inspectorTab === 'parameters'">
            <template v-if="currentNode"
              ><h3>
                <img :src="componentMap[currentNode.type]?.icon" alt="" />{{
                  currentNode.name
                }}
              </h3>
              <p
                v-if="componentMap[currentNode.type]?.source_label"
                class="wf-hint"
              >
                Источник: {{ componentMap[currentNode.type].source_label }}
              </p>
              <p v-if="currentStep" :class="{ 'wf-error': currentStep.error }">
                {{ label(currentStep.state) }} · попыток:
                {{ currentStep.attempts }} {{ currentStep.error }}
              </p>
              <template v-if="!run"
                ><label
                  >Название<input v-model="currentNode.name" @change="changed"
                /></label>
                <p class="wf-hint">{{ currentNode.id }}</p>
                <p v-if="currentNode.type === 'core.set'">
                  values: поля context.* и значения. Ссылка на входное поле:
                  =context.имя
                </p>
                <p v-if="currentNode.type === 'core.condition'">
                  path, operator (equals, contains, exists, greater), value
                </p>
                <p v-if="currentNode.type === 'core.trigger'">
                  {{
                    currentNode.parameters.action
                      ? "Процесс запускается кнопкой в карточке подходящего объекта."
                      : "При появлении объекта выбранного типа связанные процессы запускаются параллельно."
                  }}
                </p>
                <p v-if="currentNode.type === 'core.review'">
                  title и description: запрос пользователю
                </p>
                <template v-if="currentNode.type === 'core.optional'">
                  <label
                    >Установленный компонент<select
                      @change="selectOptionalTarget($event.target.value)"
                    >
                      <option value="">
                        Выберите компонент или задайте ID ниже
                      </option>
                      <option
                        v-for="(target, index) in optionalTargets"
                        :key="index"
                        :value="index"
                      >
                        {{ target.name }} · {{ target.package_id }} /
                        {{ target.component_id }}
                      </option>
                    </select></label
                  >
                  <p class="wf-hint">
                    Если плагин или компонент недоступен, используется выход
                    «Пропущено», а без его подключения — «Далее». Ошибки
                    доступного компонента обрабатываются обычным способом.
                  </p>
                </template>
                <div v-for="[key, schema] in parameterFields" :key="key">
                  <label
                    >{{ schema.title || key
                    }}<select
                      v-if="
                        currentNode.type === 'core.confluence.publish' &&
                        key === 'plugin_id'
                      "
                      aria-label="Источник Confluence"
                      :value="currentNode.parameters[key] || ''"
                      @change="editParameter(key, schema, $event.target.value)"
                    >
                      <option value="" disabled>
                        {{
                          confluenceSources.length
                            ? "Выберите источник"
                            : "Нет источников Confluence"
                        }}
                      </option>
                      <option
                        v-if="
                          currentNode.parameters[key] &&
                          !confluenceSources.some(
                            (c) => c.plugin_id === currentNode.parameters[key],
                          )
                        "
                        :value="currentNode.parameters[key]"
                        disabled
                      >
                        Источник недоступен
                      </option>
                      <option
                        v-for="source in confluenceSources"
                        :key="source.plugin_id"
                        :value="source.plugin_id"
                      >
                        {{ source.source_label }}
                      </option></select
                    ><select
                      v-else-if="schema.enum"
                      :aria-label="schema.title || key"
                      :value="currentNode.parameters[key]"
                      @change="editParameter(key, schema, $event.target.value)"
                    >
                      <option value="">Не задано</option>
                      <option
                        v-for="option in schema.enum"
                        :key="option"
                        :value="option"
                      >
                        {{ schema.enumNames?.[option] || option }}
                      </option></select
                    ><input
                      v-else-if="schema.type === 'boolean'"
                      type="checkbox"
                      :checked="currentNode.parameters[key]"
                      @change="
                        editParameter(key, schema, $event.target.checked)
                      "
                    /><textarea
                      v-else-if="schema.format === 'textarea'"
                      :value="parameterValue(key, schema)"
                      @change="editParameter(key, schema, $event.target.value)"
                    ></textarea
                    ><input
                      v-else-if="
                        ['string', 'number', 'integer'].includes(schema.type)
                      "
                      :type="schema.type === 'string' ? 'text' : 'number'"
                      :value="parameterValue(key, schema)"
                      @change="editParameter(key, schema, $event.target.value)"
                    /><textarea
                      v-else
                      :value="parameterValue(key, schema)"
                      spellcheck="false"
                      @change="editParameter(key, schema, $event.target.value)"
                    ></textarea>
                  </label>
                </div>
                <section
                  v-if="currentNode.type === 'core.trigger'"
                  class="wf-trigger-action"
                >
                  <label
                    ><input
                      type="checkbox"
                      :checked="!!currentNode.parameters.action"
                      @change="toggleObjectAction($event.target.checked)"
                    />Кнопка действия на объекте</label
                  >
                  <template v-if="currentNode.parameters.action">
                    <label
                      >Код действия<input
                        aria-label="Код действия"
                        v-model="currentNode.parameters.action.id"
                        @change="actionChanged"
                    /></label>
                    <label
                      >Текст кнопки<input
                        aria-label="Текст кнопки"
                        v-model="currentNode.parameters.action.label"
                        @change="actionChanged"
                    /></label>
                    <label
                      ><input
                        type="checkbox"
                        v-model="currentNode.parameters.action.primary"
                        @change="actionChanged"
                      />Выделить кнопку красным</label
                    >
                    <label
                      >Если проверки не пройдены<select
                        aria-label="Если проверки не пройдены"
                        :value="
                          currentNode.parameters.action.on_check_failure ||
                          'hide'
                        "
                        @change="
                          currentNode.parameters.action.on_check_failure =
                            $event.target.value;
                          actionChanged();
                        "
                      >
                        <option value="hide">Скрыть кнопку</option>
                        <option value="disable">Показать неактивной</option>
                      </select></label
                    >
                    <h4>Правила применимости кнопки</h4>
                    <p class="wf-hint">
                      Все условия должны выполниться. Они повторно проверяются
                      при нажатии. Без условий кнопка доступна для всех объектов
                      выбранного типа.
                    </p>
                    <p class="wf-hint">
                      Поля: title — тема, creator — создатель, original.status —
                      статус, original.* — другие данные объекта. Для создателя
                      выберите «Это я».
                    </p>
                    <div
                      v-for="(check, index) in currentNode.parameters.action
                        .checks || []"
                      :key="index"
                      class="wf-action-check"
                    >
                      <label
                        >Поле<input
                          aria-label="Поле условия"
                          v-model="check.path"
                          @change="actionChanged"
                          list="workflow-action-fields"
                      /></label>
                      <label
                        >Проверка<select
                          aria-label="Проверка условия"
                          v-model="check.operator"
                          @change="actionChanged"
                        >
                          <option
                            v-for="[value, label] in actionOperators"
                            :key="value"
                            :value="value"
                          >
                            {{ label }}
                          </option>
                        </select></label
                      >
                      <label
                        v-if="
                          ![
                            'exists',
                            'not_exists',
                            'is_me',
                            'in',
                            'not_in',
                          ].includes(check.operator)
                        "
                        >Тип значения<select
                          aria-label="Тип значения условия"
                          :value="typeof check.value"
                          @change="setCheckType(check, $event.target.value)"
                        >
                          <option value="string">Текст</option>
                          <option value="number">Число</option>
                          <option value="boolean">
                            Да / нет (true / false)
                          </option>
                          <option value="object">JSON</option>
                        </select></label
                      >
                      <label
                        v-if="
                          !['exists', 'not_exists', 'is_me'].includes(
                            check.operator,
                          )
                        "
                        >Значение<input
                          aria-label="Значение условия"
                          :value="
                            ['in', 'not_in'].includes(check.operator) ||
                            typeof check.value === 'object'
                              ? pretty(check.value)
                              : check.value
                          "
                          @change="setCheckValue(check, $event.target.value)"
                      /></label>
                      <label
                        v-if="
                          !['exists', 'not_exists', 'is_me'].includes(
                            check.operator,
                          )
                        "
                        ><input
                          type="checkbox"
                          v-model="check.ignore_case"
                          @change="actionChanged"
                        />Без учёта регистра</label
                      >
                      <button @click="removeActionCheck(index)">
                        Удалить условие
                      </button>
                    </div>
                    <datalist id="workflow-action-fields">
                      <option value="title" />
                      <option value="creator" />
                      <option value="original.status" />
                      <option value="original.priority" />
                      <option value="source.id" />
                      <option value="sender.address" />
                    </datalist>
                    <button @click="addActionCheck">Добавить условие</button>
                  </template>
                </section>
                <label
                  >Параметры JSON<textarea
                    v-model="parameterText"
                    spellcheck="false"
                  ></textarea></label
                ><button @click="applyParameters">Применить параметры</button>
                <details>
                  <summary>Выполнение и ошибки</summary>
                  <label
                    >Число попыток<input
                      type="number"
                      min="1"
                      max="8"
                      :value="
                        currentNode.settings?.max_attempts ||
                        currentNode.parameters?.max_attempts ||
                        3
                      "
                      @change="
                        setting('max_attempts', Number($event.target.value))
                      " /></label
                  ><label
                    >После ошибки<select
                      :value="
                        currentNode.settings?.on_error ||
                        currentNode.parameters?.on_error ||
                        'stop'
                      "
                      @change="setting('on_error', $event.target.value)"
                    >
                      <option value="stop">Остановить процесс</option>
                      <option value="branch">Перейти по ветке ошибки</option>
                      <option value="continue">
                        Продолжить (необязательный шаг)
                      </option>
                    </select></label
                  ><label
                    ><input
                      type="checkbox"
                      :checked="currentNode.settings?.optional"
                      @change="setting('optional', $event.target.checked)"
                    />Необязательный шаг</label
                  ><label
                    ><input
                      type="checkbox"
                      :checked="currentNode.settings?.require_review"
                      @change="setting('require_review', $event.target.checked)"
                    />Подтверждение внешнего действия</label
                  >
                </details>
                <button @click="testStep">Проверить этот шаг</button>
                <div class="wf-node-actions">
                  <button @click="copyNode">Дублировать</button
                  ><button @click="removeNode">Удалить шаг</button>
                </div></template
              >
              <template v-else
                ><section v-if="currentStep?.state === 'WAITING_EFFECT'">
                  <h3>Проверьте результат во внешней системе</h3>
                  <p>
                    Повтор возможен после подтверждения, что действие не было
                    выполнено.
                  </p>
                  <button @click="resolveEffect('not_performed')">
                    Действие не выполнено — повторить</button
                  ><label
                    >Подтверждённый выходной конверт<textarea
                      v-model="effectOutput"
                    ></textarea></label
                  ><button @click="resolveEffect('performed')">
                    Действие выполнено — сохранить результат
                  </button>
                </section>
                <details open>
                  <summary>Вход</summary>
                  <pre>{{ pretty(traceData.input) }}</pre>
                </details>
                <details open>
                  <summary>Выход</summary>
                  <pre>{{ pretty(traceData.output) }}</pre>
                </details>
                <details open>
                  <summary>Изменения</summary>
                  <div
                    v-for="(change, i) in traceData.changes"
                    :key="i"
                    class="wf-change"
                  >
                    <code>{{ change.path }}</code
                    ><del>
                      <pre>{{ pretty(change.before) }}</pre></del
                    ><ins>
                      <pre>{{ pretty(change.after) }}</pre>
                    </ins>
                  </div>
                </details></template
              >
            </template>
            <p v-else class="wf-empty">Выберите шаг на схеме</p>
          </template>
          <template v-else-if="inspectorTab === 'history'"
            ><h3>История движения</h3>
            <button
              v-for="(event, index) in run.history"
              :key="event.id"
              class="wf-history-item"
              :class="{ active: historyIndex === index }"
              @click="
                historyIndex = index;
                selected = event.node_id;
                inspectorTab = 'parameters';
              "
            >
              <time>{{ new Date(event.created_at).toLocaleTimeString() }}</time
              ><strong>{{
                graph.nodes.find((n) => n.id === event.node_id)?.name ||
                event.kind
              }}</strong
              ><span>{{
                event.kind === "transition"
                  ? `${stepName(event.data.from)} → ${stepName(event.data.to)}`
                  : label(event.kind.toUpperCase())
              }}</span
              ><small v-if="event.data.changes?.length"
                >Изменений: {{ event.data.changes.length }}</small
              >
            </button>
            <h3 v-if="run.children.length">Дочерние процессы</h3>
            <button
              v-for="child in run.children"
              :key="child.id"
              @click="open(child.definition_id, child.id)"
            >
              {{ child.object_type }} · {{ label(child.state) }}
            </button></template
          >
          <template v-else
            ><h3>Текущий контекст</h3>
            <pre>{{ pretty(run.output.context) }}</pre>
            <h3>История изменений контекста</h3>
            <template v-for="event in run.history" :key="event.id"
              ><div
                v-if="
                  event.data.changes?.some((c) => c.path.startsWith('/context'))
                "
                class="wf-context-entry"
              >
                <strong
                  >{{ stepName(event.node_id) }} ·
                  {{ new Date(event.created_at).toLocaleTimeString() }}</strong
                >
                <div
                  v-for="(change, i) in event.data.changes.filter((c) =>
                    c.path.startsWith('/context'),
                  )"
                  :key="i"
                  class="wf-change"
                >
                  <code>{{ change.path }}</code
                  ><del>
                    <pre>{{ pretty(change.before) }}</pre></del
                  ><ins>
                    <pre>{{ pretty(change.after) }}</pre>
                  </ins>
                </div>
              </div></template
            ></template
          >
        </aside>
        <section
          v-if="promptOpen && !run"
          class="wf-prompt-panel"
          aria-label="Редактирование через LLM"
        >
          <div class="wf-prompt-heading">
            <strong>Чат с редактором процессов</strong
            ><button @click="newPromptChat" :disabled="busy || promptLoading">
              Новый диалог</button
            ><button
              @click="closePrompt()"
              :disabled="promptApplying"
              aria-label="Закрыть чат"
            >
              ×
            </button>
          </div>
          <div
            ref="promptLog"
            class="wf-prompt-log"
            role="log"
            aria-label="Диалог с LLM"
            aria-live="polite"
            @scroll="
              promptFollow =
                $event.target.scrollHeight -
                  $event.target.scrollTop -
                  $event.target.clientHeight <
                48
            "
          >
            <p v-if="!promptMessages.length" class="wf-prompt-hint">
              Опишите изменения. На уточняющие вопросы можно отвечать отдельными
              сообщениями. Доступные источники редактор найдёт сам.
            </p>
            <article
              v-for="(message, index) in promptMessages"
              :key="index"
              class="wf-prompt-message"
              :class="[message.role, message.state]"
            >
              <strong>{{ message.role === "user" ? "Вы" : "Редактор" }}</strong>
              <p>{{ message.content || "Готовлю ответ…" }}</p>
            </article>
            <div v-if="promptProposal">
              <details v-if="promptProposal.graph">
                <summary>Изменения графа</summary>
                <pre>{{ JSON.stringify(promptProposal.changes, null, 2) }}</pre>
              </details>
            </div>
          </div>
          <p v-if="promptLoading" class="wf-prompt-status" role="status">
            {{ promptStatus
            }}<span v-if="promptReceived">
              · Получено {{ promptReceived.toLocaleString() }} символов</span
            >
          </p>
          <label for="wf-llm-prompt">Сообщение редактору</label>
          <div class="wf-prompt-compose">
            <textarea
              id="wf-llm-prompt"
              v-model="promptText"
              rows="2"
              maxlength="8000"
              :disabled="promptLoading"
              placeholder="Опишите изменение или ответьте на вопрос"
              @keydown.ctrl.enter.prevent="generatePrompt"
              @keydown.meta.enter.prevent="generatePrompt"
            />
            <button
              class="primary"
              @click="generatePrompt"
              :disabled="busy || promptLoading || !promptText.trim()"
            >
              Отправить
            </button>
          </div>
          <button v-if="promptLoading && !promptApplying" @click="cancelPrompt">
            Отменить запрос
          </button>
          <small class="wf-prompt-hint"
            >Ctrl/⌘+Enter — отправить. Проверенные изменения сохраняются
            автоматически.</small
          >
        </section>
      </div>
    </template>
    <div v-if="importPackage" class="wf-modal-backdrop">
      <section
        class="wf-input-picker"
        role="dialog"
        aria-modal="true"
        aria-label="Импорт процесса"
      >
        <header>
          <h2>Импорт процесса</h2>
          <button
            @click="
              importPackage = null;
              importReport = null;
            "
          >
            ×
          </button>
        </header>
        <p>
          Импорт создаст новый отключённый черновик. Проверьте код JavaScript и
          выберите локальные источники.
        </p>
        <template v-if="importReport"
          ><p
            v-for="issue in importReport.issues"
            :key="issue"
            class="wf-error"
          >
            {{ issue }}
          </p>
          <p
            v-for="item in importReport.optional_components || []"
            :key="item.node_id"
            class="wf-hint"
          >
            Опционально: {{ item.package_id }} / {{ item.component_id }} —
            {{ item.available ? "доступен" : "будет пропущен" }}
            {{ item.error || "" }}
          </p>
          <label v-for="item in importReport.plugins" :key="item.dependency.id"
            >{{ item.dependency.package_id }} /
            {{ item.dependency.component_id }} · версия
            {{ item.dependency.component_version
            }}<select
              v-model="importMapping.plugins[item.dependency.id]"
              @change="checkImport"
            >
              <option value="">Выберите установленный компонент</option>
              <option
                v-for="candidate in item.candidates"
                :key="candidate.id"
                :value="candidate.id"
              >
                {{ candidate.label }}
              </option>
            </select></label
          ><label v-for="item in importReport.bindings" :key="item.binding.id"
            >{{ item.binding.id }} ·
            {{ item.binding.source_type || item.binding.package_id
            }}<select
              v-model="importMapping.bindings[item.binding.id]"
              @change="checkImport"
            >
              <option value="">Выберите локальный источник</option>
              <option
                v-for="candidate in item.candidates"
                :key="candidate.id"
                :value="candidate.id"
              >
                {{ candidate.label }}
              </option>
            </select></label
          >
          <p v-if="importReport.ready">
            Проверка пройдена. Секреты, история и активные запуски не
            переносятся.
          </p></template
        >
        <footer>
          <button
            @click="
              importPackage = null;
              importReport = null;
            "
          >
            Отмена</button
          ><button
            class="primary"
            :disabled="!importReport?.ready || busy"
            @click="confirmImport"
          >
            Импортировать черновик
          </button>
        </footer>
      </section>
    </div>
    <div v-if="singleStep" class="wf-modal-backdrop">
      <section
        class="wf-input-picker"
        role="dialog"
        aria-modal="true"
        aria-label="Проверка шага"
      >
        <header>
          <h2>Проверка шага</h2>
          <button @click="singleStep = false">×</button>
        </header>
        <p>
          Входной конверт JSON. Изменения выполняются в отдельной области
          симуляции.
        </p>
        <textarea
          v-model="singleInput"
          spellcheck="false"
          style="min-height: 350px"
        ></textarea>
        <footer>
          <button @click="singleStep = false">Отмена</button
          ><button class="primary" @click="startStep">Проверить</button>
        </footer>
      </section>
    </div>
    <div v-if="picker" class="wf-modal-backdrop" @click.self="picker = false">
      <section
        class="wf-input-picker"
        role="dialog"
        aria-modal="true"
        aria-label="Вход симуляции"
      >
        <header>
          <h2>Вход симуляции</h2>
          <button @click="picker = false">×</button>
        </header>
        <p>
          Выберите объект. Симуляция получит его снимок в отдельной области
          данных.
        </p>
        <label
          >Стартовый узел<select v-model="startNode">
            <option v-for="n in starts" :key="n.id" :value="n.id">
              {{ n.name }}
            </option>
          </select></label
        >
        <div class="wf-input-search">
          <select v-model="inputType" aria-label="Вид объекта">
            <option value="">Все объекты</option>
            <option value="email">Письма</option>
            <option value="message">Сообщения</option>
            <option value="result">Результаты встреч</option>
            <option value="merge_request">MR</option>
            <option value="meeting">Встречи</option>
            <option value="task">Задачи</option>
            <option value="assignment">Поручения</option>
            <option value="document">Документы</option>
            <option value="thread">Переписки</option></select
          ><input
            v-model="search"
            type="search"
            placeholder="Найти по теме или названию"
            autofocus
          />
        </div>
        <p v-if="requesting">Поиск…</p>
        <div class="wf-input-results">
          <button
            v-for="item in inputs"
            :key="`${item.object_type}:${item.id}`"
            :class="{
              active:
                chosen?.id === item.id &&
                chosen?.object_type === item.object_type,
            }"
            @click="chosen = item"
          >
            <strong>{{ item.title || "Без темы" }}</strong
            ><small
              >{{ item.subtype }} ·
              {{ new Date(item.date).toLocaleString() }}</small
            >
          </button>
          <p v-if="!inputs.length && !requesting">Подходящих объектов нет</p>
        </div>
        <footer>
          <button @click="picker = false">Отмена</button
          ><button
            class="primary"
            :disabled="!chosen || busy"
            @click="simulate"
          >
            Запустить симуляцию
          </button>
        </footer>
      </section>
    </div>
  </div>
</template>

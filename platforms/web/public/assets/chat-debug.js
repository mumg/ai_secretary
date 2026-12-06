(() => {
  "use strict";
  const $ = id => document.getElementById(id);
  const labels = { RUNNING: "Выполняется", COMPLETED: "Завершено", FAILED: "Ошибка" };
  const root = $("debug-calls");
	const parameters = new URLSearchParams(location.search);
	if (parameters.get("errors") === "1") {
	  $("debug-auto-scroll").closest("label").hidden = true;
	  document.querySelectorAll(".debug-filter").forEach(node => { node.hidden = true; });
	  const requestID = parameters.get("request_id");
	  document.title = "Ошибки LLM";
	  document.querySelector("h1").textContent = "Ошибки LLM";
	  $("debug-status").textContent = "Сохранённые запросы и ответы · 90 дней";
	  $("debug-clear").textContent = "Обновить";
	  $("debug-close").onclick = () => window.close();
	  async function get(path) {
	    const response = await fetch(path, {credentials:"same-origin",cache:"no-store"});
	    if (!response.ok) throw Error("Не удалось загрузить сохранённый обмен");
	    return response.json();
	  }
	  const showError = error => {$("debug-error").textContent=error.message;$("debug-error").hidden=false;};
	  async function load(before) {
	    $("debug-error").hidden=true;
	    const query = new URLSearchParams({limit:"30"});
	    if (requestID && /^\d+$/.test(requestID)) query.set("request_id", requestID);
	    if (before) query.set("before", before);
	    const page = await get("/api/v1/system/llm-errors?" + query);
	    if (!before) root.replaceChildren();
	    for (const item of page.items) {
	      const article=document.createElement("article");article.className="debug-call";
	      const title=document.createElement("h2");title.textContent=`${item.model || "LLM"} · ${item.request_type || "Анализ"}`;
	      const meta=document.createElement("p");meta.textContent=`${new Date(item.created_at).toLocaleString()} · ${item.error || item.outcome}`;
	      const button=document.createElement("button");button.type="button";button.textContent="Открыть запрос и ответ";
	      button.onclick=async()=>{
	        button.disabled=true;
	        try {
	          const record=await get("/api/v1/system/llm-errors/"+encodeURIComponent(item.id));
	          const x=record.exchange;
	          const sections = [];
	          if (x.dispatch) {
	            const {wire_schema_json, wire_verdict, ...validation} = x.dispatch;
	            const verdicts = {
	              wire_schema_violation: "Ответ провайдера нарушил отправленную JSON-схему ещё до обработки вызовов сервером.",
	              invalid_json: "Текст ответа провайдера не является корректным JSON.",
	              wire_schema_valid: "Ответ прошёл проверку отправленной JSON-схемы. Причина отказа исполнителя указана ниже.",
	              schema_unavailable: "Сохранённую схему не удалось проверить локально.",
	              missing_evidence: "Для проверки требуются исходный текст ответа и отправленная схема."
	            };
	            if (verdicts[wire_verdict]) sections.push(["Где обнаружена ошибка", verdicts[wire_verdict]]);
	            sections.push(["Проверка вызовов до запуска", JSON.stringify(validation,null,2)]);
	            if (wire_schema_json) sections.push(["Схема ответа в порядке передачи модели", wire_schema_json]);
	          }
	          sections.push([x.request_sent ? "Отправленный запрос" : "Запрос не отправлен",JSON.stringify(x.request,null,2)],
	            ["Полученный ответ",x.response || "Ответ не получен"],
	            ["Текст генерации",x.output || ""]);
	          for (const [heading,value] of sections) {
	            const h=document.createElement("h3");h.textContent=heading;
	            const pre=document.createElement("pre");pre.textContent=value;
	            article.append(h,pre);
	          }
	          const details=document.createElement("p");
	          details.textContent=`${x.app_version || ""} · HTTP ${x.http_status || "—"} · Попытка ${x.http_attempt || "—"}${x.response_truncated ? " · Ответ сохранён частично: превышен предел 16 МиБ" : ""}${(!x.response_complete || (x.http_status===200 && !x.generation_complete)) && x.response ? " · Получен фрагмент ответа" : ""}`;
	          article.append(details);
	          const download=document.createElement("button");download.type="button";download.textContent="Скачать JSON";
	          download.onclick=()=>{
	            const url=URL.createObjectURL(new Blob([JSON.stringify(record,null,2)],{type:"application/json"}));
	            const link=document.createElement("a");link.href=url;link.download=`llm-error-${item.id}.json`;link.click();
	            setTimeout(()=>URL.revokeObjectURL(url),1000);
	          };
	          article.append(download);button.remove();
	        } catch(error) {button.disabled=false;showError(error);}
	      };
	      article.append(title,meta,button);root.append(article);
	    }
	    if (!root.children.length) {const empty=document.createElement("p");empty.textContent="Сохранённых ошибок пока нет";root.append(empty);}
	    if (page.has_more) {
	      const more=document.createElement("button");more.textContent="Загрузить ещё";
	      more.onclick=async()=>{more.disabled=true;try{await load(page.items.at(-1).id);more.remove();}catch(error){more.disabled=false;showError(error);}};
	      root.append(more);
	    }
	  }
	  $("debug-clear").onclick=()=>load().catch(showError);
	  load().catch(showError);
	  return;
	}
  // This preference belongs only to this window; never persist it in storage.
  const autoScroll = $("debug-auto-scroll");
  autoScroll.checked = true;
  const showRequests = $("debug-show-requests"), showTools = $("debug-show-tools");
  showRequests.checked = showTools.checked = true;
  function applyFilters(article) {
    const exchange = article.querySelector(".debug-exchange");
    const execution = article.querySelector(".debug-execution");
    if (exchange) exchange.hidden = !showRequests.checked;
    if (execution) execution.hidden = !showTools.checked;
    article.hidden = !(showRequests.checked && exchange) && !(showTools.checked && execution);
  }
  showRequests.onchange = showTools.onchange = () => {
    for (const article of root.children) applyFilters(article);
  };
  let latestText = null;
  const followLatestText = () => {
    if (autoScroll.checked && latestText?.isConnected && !latestText.closest("[hidden]")) latestText.scrollIntoView?.({block:"end",behavior:"instant"});
  };
  autoScroll.onchange = followLatestText;
  const stream = new EventSource("/api/v1/chat/debug/live");
  function render(event) {
    const call = event.call;
    if (!call?.id) return;
    if (event.event === "tool_result" || event.event === "decision_rejected") {
      const rejected = event.event === "decision_rejected";
      const failed = rejected || call.status !== "COMPLETED";
      let article = [...root.children].find(item => item.dataset.callId === call.id);
      if (!article) {
        article = document.createElement("article"); article.className = "debug-call"; article.dataset.callId = call.id;
        root.append(article);
      }
      article.replaceChildren();
      article.dataset.outcome = failed ? "error" : "success";
      const title = document.createElement("h2");
      title.textContent = rejected ? "Решение модели отклонено до исполнения" : `Результат инструмента · ${call.tool_id || "—"}`;
      const meta = document.createElement("p"); meta.className = "debug-meta";
      const status = rejected ? "Отклонено" : failed ? `Ошибка · ${call.status || "—"}` : "Успешно";
      meta.textContent = `${status} · Запрос ${call.request_id || "—"}${call.execution_step_id ? ` · Шаг ${call.execution_step_id}` : ""}`;
      const section = document.createElement("section"); section.className = "debug-execution";
      const fields = rejected ? [["Причина", call.error], ["Решение модели", call.decision]] :
        failed ? [["Ошибка", call.errors ?? call.error ?? {status: call.status}], ["Полученные данные", call.result]] : [["Результат вызова", call.result]];
      for (const [heading, value] of fields) {
        if (value === undefined) continue;
        const h = document.createElement("h3"); h.textContent = heading;
        const pre = document.createElement("pre"); pre.className = "debug-execution-data";
        pre.textContent = JSON.stringify(value, null, 2);
        section.append(h, pre);
        latestText = pre;
      }
      article.append(title, meta, section);
      applyFilters(article);
      followLatestText();
      return;
    }
    let article = [...root.children].find(item => item.dataset.callId === call.id);
    if (!article) {
      article = document.createElement("article"); article.className = "debug-call"; article.dataset.callId = call.id;
      const exchange = document.createElement("section"); exchange.className = "debug-exchange";
      for (const [tag, className, text] of [["h2", "debug-title", `${root.children.length + 1}. ${call.purpose || call.schema || "Вызов модели"}`], ["p", "debug-meta", ""], ["h3", "", "Запрос к модели"], ["pre", "debug-request", "Запрос отправлен до открытия окна."], ["h3", "debug-reasoning-title", "Рассуждения модели"], ["pre", "debug-reasoning", ""], ["h3", "", "Ответ модели"], ["pre", "debug-response", ""], ["p", "debug-error", ""]]) {
        const node = document.createElement(tag); node.className = className; node.textContent = text;
        node.hidden = className === "debug-reasoning-title" || className === "debug-reasoning";
        if (className === "debug-title" || className === "debug-meta") article.append(node);
        else exchange.append(node);
      }
      article.append(exchange);
      root.append(article);
    }
    article.querySelector(".debug-meta").textContent = [call.model, call.schema, labels[call.status] || "Выполняется"].filter(Boolean).join(" · ");
    latestText = article.querySelector(".debug-meta");
    if (event.event === "request") {
      latestText = article.querySelector(".debug-request");
      latestText.textContent = JSON.stringify(call.request, null, 2);
    }
    if (event.event === "reasoning") {
      article.querySelector(".debug-reasoning-title").hidden = false;
      const reasoning = article.querySelector(".debug-reasoning");
      reasoning.hidden = false;
      reasoning.textContent += call.text || "";
      latestText = reasoning;
    }
    if (event.event === "delta") {
      latestText = article.querySelector(".debug-response");
      latestText.textContent += call.text || "";
    }
    if (event.event === "finished") {
      article.dataset.outcome = call.error || call.status === "FAILED" ? "error" : "success";
      article.querySelector(".debug-error").textContent = call.error || "";
      article.querySelector(".debug-error").hidden = !call.error;
      latestText = call.error ? article.querySelector(".debug-error") :
        [".debug-response", ".debug-reasoning", ".debug-request"].map(selector=>article.querySelector(selector)).find(node=>node&&!node.hidden&&node.textContent) || latestText;
    }
    applyFilters(article);
    if (latestText?.closest("[hidden]") && !article.hidden) {
      latestText = [".debug-response", ".debug-meta"].map(selector => article.querySelector(selector)).find(node => node && !node.closest("[hidden]"));
    }
    followLatestText();
  }
  stream.onmessage = message => {
    try {
      const event = JSON.parse(message.data);
      if (event.type === "connected") {
        root.replaceChildren();
        latestText = null;
        $("debug-status").textContent = "Подключено · только живой обмен";
        $("debug-error").hidden = true;
      } else if (event.type === "llm_debug") render(event);
    } catch { /* Wait for the next complete event. */ }
  };
  stream.onerror = () => { $("debug-error").textContent = "Связь прервана. Переподключаюсь без загрузки истории…"; $("debug-error").hidden = false; };
  $("debug-clear").onclick = () => { root.replaceChildren(); latestText = null; };
  $("debug-close").onclick = () => { stream.close(); window.close(); };
  window.addEventListener("beforeunload", () => stream.close());
  window.addEventListener("pagehide", () => stream.close());
})();

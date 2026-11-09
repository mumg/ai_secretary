(() => {
  "use strict";
  const $ = id => document.getElementById(id);
  const labels = { RUNNING: "Выполняется", COMPLETED: "Завершено", FAILED: "Ошибка" };
  const root = $("debug-calls");
  function showProgram(article, output) {
    let plan;
    try {
      plan = JSON.parse(output.trim().replace(/^```(?:json)?\s*\n([\s\S]*?)\n```\s*$/i, "$1"));
    } catch { return null; } // Keep streaming JSON untouched until it is complete.
    if (!plan || typeof plan.program !== "string" || !plan.program.trim()) return null;
    let section = article.querySelector(".debug-program");
    if (!section) {
      section = document.createElement("section"); section.className = "debug-program";
      const heading = document.createElement("h3"); heading.textContent = "Сгенерированный скрипт · JavaScript";
      const note = document.createElement("p"); note.className = "debug-meta";
      note.textContent = "Код из ответа модели. Генерация не означает, что скрипт прошёл проверку или был выполнен.";
      const code = document.createElement("pre"); code.className = "debug-program-code";
      const copy = document.createElement("button"); copy.type = "button"; copy.textContent = "Копировать скрипт";
      copy.onclick = async () => {
        try {
          await navigator.clipboard.writeText(code.textContent);
          copy.textContent = "Скопировано";
        } catch { copy.textContent = "Не удалось скопировать — выделите код"; }
      };
      section.append(heading, note, copy, code);
      article.append(section);
    }
    const code = section.querySelector(".debug-program-code");
    code.textContent = plan.program;
    return code;
  }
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
	          for (const [heading,value] of [[x.request_sent ? "Отправленный запрос" : "Запрос не отправлен",JSON.stringify(x.request,null,2)],
	            ["Полученный ответ",x.response || "Ответ не получен"],
	            ["Текст генерации",x.output || ""]]) {
	            const h=document.createElement("h3");h.textContent=heading;
	            const pre=document.createElement("pre");pre.textContent=value;
	            article.append(h,pre);
	          }
	          const details=document.createElement("p");
	          details.textContent=`${x.app_version || ""} · HTTP ${x.http_status || "—"} · Попытка ${x.http_attempt || "—"}${x.response_truncated ? " · Ответ сохранён частично: превышен предел 16 МиБ" : ""}${(!x.response_complete || (x.http_status===200 && !x.generation_complete)) && x.response ? " · Получен фрагмент ответа" : ""}`;
	          article.append(details);
	          showProgram(article, x.output || "");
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
  const showRequests = $("debug-show-requests"), showScripts = $("debug-show-scripts");
  showRequests.checked = showScripts.checked = true;
  function applyFilters(article) {
    const exchange = article.querySelector(".debug-exchange");
    const program = article.querySelector(".debug-program");
    if (exchange) exchange.hidden = !showRequests.checked;
    if (program) program.hidden = !showScripts.checked;
    article.hidden = !(showRequests.checked && exchange) && !(showScripts.checked && program);
  }
  showRequests.onchange = showScripts.onchange = () => {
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
    if (["program_result", "program_error", "program_tool_result"].includes(event.event)) {
      const failed = event.event === "program_error" || event.event === "program_tool_result" && call.status !== "COMPLETED";
      const tool = event.event === "program_tool_result";
      const rejected = call.phase === "validation";
      let article = [...root.children].find(item => item.dataset.callId === call.id);
      if (!article) {
        article = document.createElement("article"); article.className = "debug-call"; article.dataset.callId = call.id;
        root.append(article);
      }
      article.replaceChildren();
      article.dataset.outcome = failed ? "error" : "success";
      const title = document.createElement("h2");
      title.textContent = tool ? `Результат инструмента · ${call.tool_id || "—"}` :
        rejected ? "Скрипт отклонён до запуска" : failed ? "Ошибка выполнения скрипта" : "Результат выполнения скрипта";
      const meta = document.createElement("p"); meta.className = "debug-meta";
      const status = failed ? "Ошибка" : tool ? "Успешно" : "Скрипт вернул результат";
      meta.textContent = `${status} · Запрос ${call.request_id || "—"} · Ревизия ${call.revision || "—"}${call.execution_step_id ? ` · Шаг ${call.execution_step_id}` : ""}`;
      article.append(title, meta);
      showProgram(article, JSON.stringify({program: call.program}));
      let section = article.querySelector(".debug-program");
      if (!section) {
        section = document.createElement("section"); section.className = "debug-program"; article.append(section);
      } else {
        section.querySelector("h3").textContent = rejected ? "Отклонённый скрипт · JavaScript" : failed ? "Скрипт с ошибкой · JavaScript" : "Исполненный скрипт · JavaScript";
        section.querySelector(".debug-meta").textContent = rejected ? "Скрипт не исполнялся: ошибка проверки перед запуском." :
          failed ? "Ошибка фактического исполнения. Успешные вызовы до ошибки могли уже выполниться." :
          "Фактический return скрипта. Достижение цели проверяется отдельно; это не ответ модели.";
      }
      const fields = failed ? [["Ошибка", call.error ?? {status: call.status}, "debug-program-error"]] : [];
      if (!failed) fields.push([tool ? "Результат вызова" : "Возвращённое значение · return", call.result, "debug-program-result"]);
      if (!tool && !failed) fields.push(["Часть результата для модели · model_output", call.result?.model_output, "debug-program-model-output"]);
      if (tool && failed && call.result !== undefined) fields.push(["Полученные данные", call.result, "debug-program-result"]);
      for (const [heading, value, className] of fields) {
        const h = document.createElement("h3"); h.textContent = heading;
        const pre = document.createElement("pre"); pre.className = className;
        pre.textContent = value === undefined ? "Не задано" : JSON.stringify(value, null, 2);
        section.append(h, pre);
        latestText = pre;
      }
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
      latestText = showProgram(article, latestText.textContent) || latestText;
    }
    if (event.event === "finished") {
      article.dataset.outcome = call.error || call.status === "FAILED" ? "error" : "success";
      article.querySelector(".debug-error").textContent = call.error || "";
      article.querySelector(".debug-error").hidden = !call.error;
      latestText = call.error ? article.querySelector(".debug-error") :
        [".debug-program-code", ".debug-response", ".debug-reasoning", ".debug-request"].map(selector=>article.querySelector(selector)).find(node=>node&&!node.hidden&&node.textContent) || latestText;
    }
    applyFilters(article);
    if (latestText?.closest("[hidden]") && !article.hidden) {
      latestText = [".debug-program-code", ".debug-response", ".debug-meta"].map(selector => article.querySelector(selector)).find(node => node && !node.closest("[hidden]"));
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

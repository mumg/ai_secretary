(function () {
  "use strict";
  function create({button, api, getSession, ensureSession, tr = text => text}) {
    let dialog = null, session = null, items = [], timer = null, busy = false, generation = 0, writeError = false;
    const el = (tag, text, className) => {
      const node = document.createElement(tag);
      if (text != null) node.textContent = tr(text);
      if (className) node.className = className;
      return node;
    };
    function close() {
      generation++;
      clearTimeout(timer); timer = null;
      const old = dialog; dialog = null; session = null; busy = false; writeError = false;
      button.setAttribute("aria-expanded", "false");
      if (old) { if (old.open) old.close(); old.remove(); }
    }
    function render() {
      if (!dialog) return;
      const list = dialog.querySelector("[data-skills-list]");
      const focused = document.activeElement?.dataset?.skillId;
      list.replaceChildren();
      if (!items.length) list.append(el("p", "Доступных навыков пока нет.", "muted"));
      for (const item of items) {
        const row = el("div", null, "chat-skill-choice"), toggle = el("label", null, "chat-skill-toggle");
        const input = el("input"); input.type = "checkbox"; input.dataset.skillId = item.id;
        input.checked = item.active === true;
        input.disabled = busy || (!item.available && !item.active);
        const text = el("span"), title = el("strong", item.id), description = el("span", item.description, "muted");
        text.append(title, description);
        if (item.reason) text.append(el("span", item.reason, "inline-error"));
        toggle.append(input, text); row.append(toggle); list.append(row);
        if (item.selected === true && !item.available) {
          const clear = el("button", "Снять выбор");clear.type="button";clear.disabled=busy;
          clear.setAttribute("aria-label",tr("Снять выбор")+": "+item.id);
          clear.onclick=()=>void save(item.id,false);row.append(clear);
        }
        if (item.id === focused) input.focus();
      }
    }
    async function refresh() {
      if (!dialog || busy) return;
      const token = generation, target = session;
      try {
        const result = await api(`/chat/sessions/${encodeURIComponent(target)}/skills`);
        if (!dialog || token !== generation || getSession() !== target || busy) return;
        if (!writeError) dialog.querySelector("[data-skills-error]").textContent = "";
        dialog.querySelector("[data-skills-status]").textContent = tr("Выбор действует только в этом чате. Одновременно — до трёх навыков.");
        if (JSON.stringify(items) !== JSON.stringify(result.items)) { items = result.items; render(); }
        else if (!items.length) render();
      } catch (error) {
        if (dialog && token === generation) {
          dialog.querySelector("[data-skills-error]").textContent = error.message;
          dialog.querySelector("[data-skills-status]").textContent = "";
        }
      }
    }
    async function change(event) {
      const input = event.target.closest("input[data-skill-id]");
      if (!input || busy || !dialog) return;
      await save(input.dataset.skillId,input.checked);
    }
    async function save(id,active) {
      if (busy || !dialog) return;
      const target = session, token = ++generation;
      busy = true; render();
      writeError = false;
      dialog.querySelector("[data-skills-status]").textContent = tr("Сохраняю выбор…");
      dialog.querySelector("[data-skills-error]").textContent = "";
      try {
        const result = await api(`/chat/sessions/${encodeURIComponent(target)}/skills/${encodeURIComponent(id)}`, {method:"PUT",body:JSON.stringify({active})});
        if (!dialog || token !== generation || getSession() !== target) return;
        items = result.items;
      } catch (error) {
        if (dialog && token === generation) {writeError=true;dialog.querySelector("[data-skills-error]").textContent = error.message;}
      } finally {
        if (dialog && token === generation) {
          busy = false; render();
          dialog.querySelector("[data-skills-status]").textContent = tr("Выбор действует только в этом чате. Одновременно — до трёх навыков.");
          for (const input of dialog.querySelectorAll("input[data-skill-id]")) if (input.dataset.skillId===id && !input.disabled) input.focus();
        }
      }
    }
    async function open() {
      if (dialog) {dialog.querySelector("[data-close]").focus();return;}
      button.disabled = true;
      try {
        const target = getSession() || await ensureSession();
        if (!target || target !== getSession()) return;
        session = target; items = []; generation++;
        dialog = el("dialog", null, "chat-skills-dialog");
        dialog.setAttribute("aria-labelledby", "chat-skills-title");
        const header = el("header", null, "chat-skills-heading"), title = el("h2", "Навыки чата");title.id = "chat-skills-title";
        const exit = el("button", "×");exit.type="button";exit.dataset.close="";exit.setAttribute("aria-label",tr("Закрыть"));exit.onclick=close;
        header.append(title, exit);
        const body = el("div", null, "chat-skills-body"), status = el("p", "Загрузка навыков…", "muted"), error = el("p", "", "inline-error"), list = el("div");
        status.dataset.skillsStatus=""; status.setAttribute("role","status");error.dataset.skillsError="";error.setAttribute("role","alert");list.dataset.skillsList="";
        body.append(status,error,list);dialog.append(header,body);dialog.addEventListener("change",change);dialog.addEventListener("cancel",event=>{event.preventDefault();close();});
        document.body.append(dialog);dialog.showModal();button.setAttribute("aria-expanded","true");
        const current = dialog;
        const poll = async()=>{if(dialog !== current)return;if(getSession()!==session){close();return;}await refresh();if(dialog===current)timer=setTimeout(poll,2500);};
        void poll();
      } catch (error) {
        close();button.dispatchEvent(new CustomEvent("chat-skills-error",{detail:error.message}));
      } finally {button.disabled=false;}
    }
    button.onclick=()=>void open();
    return {open,close,selectSession(id){if(dialog && session!==id)close();},destroy(){close();button.onclick=null;}};
  }
  window.SecretaryChatSkills = {create};
})();

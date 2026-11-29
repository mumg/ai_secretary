(() => {
  "use strict";
  const form = document.getElementById("ai-instructions-form");
  if (!form) return;
  const checkbox = document.getElementById("markImportant");
  const submit = form.querySelector('[type="submit"]');
  const message = document.getElementById("ai-instructions-message");
  const endpoint = "/api/v1/admin/ai-instructions";
  const translate = (text) => window.SecretaryI18n?.t?.(text) ?? text;
  let enabled = false;

  async function request(values) {
    const options = values === undefined ? { cache: "no-store" } : {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(values),
    };
    const response = await fetch(endpoint, options);
    if (!response.ok) {
      const error = await response.json().catch(() => ({}));
      throw Error(error.detail || response.status);
    }
    return response.json();
  }

  function setBusy(busy) {
    checkbox.disabled = submit.disabled = busy;
  }

  async function save(values, flagChanged = false) {
    setBusy(true);
    try {
      const result = await request(values);
      enabled = checkbox.checked = result.important_enabled === true;
      if (flagChanged) {
        try {
          localStorage.setItem("secretary.important.changed", String(Date.now()));
        } catch {
          // The server also publishes the change over the realtime connection.
        }
      }
      message.textContent = translate("Сохранено");
    } catch (error) {
      checkbox.checked = enabled;
      message.textContent = error.message;
    } finally {
      setBusy(false);
    }
  }

  checkbox.onchange = () => save({ important_enabled: checkbox.checked }, true);
  form.onsubmit = (event) => {
    event.preventDefault();
    if (!submit.disabled) void save({ text: form.elements.text.value });
  };
  void (async () => {
    try {
      const settings = await request();
      form.elements.text.value = settings.text ?? "";
      enabled = checkbox.checked = settings.important_enabled === true;
      setBusy(false);
    } catch (error) {
      message.textContent = error.message;
    }
  })();
})();

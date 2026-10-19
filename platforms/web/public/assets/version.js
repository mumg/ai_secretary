(() => {
  "use strict";
  const label = document.getElementById("app-version");
  if (!label) return;
  fetch("/api/v1/system/version", {cache: "no-store"})
    .then(response => {
      if (!response.ok) throw new Error("Version request failed");
      return response.json();
    })
    .then(data => {
      if (typeof data.current_version !== "string" || !/^\d+\.\d+\.\d+(?:\+dev\.\d{14})?$/.test(data.current_version)) {
        throw new Error("Invalid version");
      }
      label.textContent = (globalThis.SecretaryI18n?.t || (text => text))("Версия") + " " + data.current_version;
    })
    .catch(() => { label.textContent = ""; });
})();

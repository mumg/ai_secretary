(() => {
  'use strict';
  const form = document.getElementById('mcp-agent-create');
  if (!form) return;

  const api = '/api/v1/admin/mcp-clients';
  const endpoint = document.getElementById('mcp-agent-endpoint');
  const credentials = document.getElementById('mcp-agent-credentials');
  const token = document.getElementById('mcp-agent-token');
  const list = document.getElementById('mcp-agent-clients');
  const status = document.getElementById('mcp-agent-status');
  const translate = text => window.SecretaryI18n?.t?.(text) || text;
  let generation = 0;

  function showEndpoint(path) {
    endpoint.value = new URL(path, window.location.origin).href;
  }

  showEndpoint(endpoint.value);

  async function request(path, options) {
    const response = await fetch(path, options);
    if (response.status === 204) return null;
    if (response.ok) return response.json();
    const problem = await response.json().catch(() => ({}));
    throw Error(problem.detail || response.status);
  }

  async function refresh() {
    const current = ++generation;
    try {
      const response = await request(api);
      if (current !== generation) return;
      showEndpoint(response.endpoint);
      list.replaceChildren(...response.items.map(client => {
        const item = document.createElement('li');
        const label = document.createElement('span');
        label.textContent = client.label;
        item.append(label);
        if (client.last_used_at) {
          item.append(' · ' + new Date(client.last_used_at).toLocaleString() + ' ');
        }
        const revoke = document.createElement('button');
        revoke.type = 'button';
        revoke.textContent = translate('Отозвать токен');
        revoke.addEventListener('click', async () => {
          if (!window.confirm(translate('Отозвать доступ этого клиента MCP?'))) return;
          revoke.disabled = true;
          try {
            await request(api + '/' + encodeURIComponent(client.id), {method: 'DELETE'});
            item.remove();
            if (credentials.dataset.clientId === client.id) {
              token.value = '';
              credentials.hidden = true;
            }
            await refresh();
          } catch (error) {
            status.textContent = error.message;
          } finally {
            revoke.disabled = false;
          }
        });
        item.append(' ', revoke);
        return item;
      }));
    } catch (error) {
      if (current === generation) status.textContent = error.message;
    }
  }

  form.addEventListener('submit', async event => {
    event.preventDefault();
    const submit = form.querySelector('button[type=submit]');
    submit.disabled = true;
    status.textContent = '';
    try {
      const client = await request(api, {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({label: form.elements.label.value}),
      });
      credentials.dataset.clientId = client.id;
      showEndpoint(client.endpoint);
      token.value = client.token;
      credentials.hidden = false;
      form.reset();
      await refresh();
    } catch (error) {
      status.textContent = error.message;
    } finally {
      submit.disabled = false;
    }
  });

  document.querySelector('[data-panel=mcpAgents]')?.addEventListener('click', refresh);
  if (window.location.hash === '#mcpAgents') void refresh();
})();

import { preciseJSON, errorDetail } from './plugin.mjs';
import { createHash } from 'node:crypto';
import { MTSChatSocket, listChannels } from './chat.mjs';

const gateway = 'https://gw.mts-link.ru';
const callback = 'mtslink://mobile/login';

async function request(path, body) {
  const response = await fetch(gateway + path, { method: 'POST', redirect: 'manual',
    headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
    body: JSON.stringify(body), signal: AbortSignal.timeout(45000) });
  if (!response.ok) throw new Error(`МТС Линк: HTTP ${response.status}`);
  const text = await response.text();
  if (text.length > 1 << 20) throw new Error('Ответ МТС Линк слишком велик');
  return preciseJSON(text);
}

async function organizations(email) {
  if (typeof email !== 'string' || email.length > 320 || !email.includes('@'))
    throw new Error('Укажите рабочий email');
  const response = await request('/ssoExternal/ExternalSSO.GetLoginOrganizationsByEmail', { email });
  if (!Array.isArray(response?.value?.items)) throw new Error('Некорректный ответ МТС Линк');
  return response.value.items;
}

function methods(items) {
  const out = [];
  for (const org of items) for (const [index, method] of (Array.isArray(org.methods) ? org.methods : []).entries()) {
    const kind = method.type === 'SAMLLoginMethod' ? 'SAML' : method.type === 'OAuthLoginMethod' ? 'OAuth' : '';
    if (kind) out.push({ id: `${org.id}:${index}`, label: `${org.name} (${kind})` });
  }
  return out;
}

async function channels(input) {
  const settings = input.settings || {};
  const signature = createHash('sha256').update(JSON.stringify([
    settings.base_url, settings.access_token, settings.refresh_token || '',
  ])).digest('hex');
  const saved = input.tokens;
  let tokens = saved?.signature === signature && saved.access && saved.refresh
    ? saved : { signature, access: settings.access_token, refresh: settings.refresh_token };
  if (!tokens.access) throw new Error('Сначала выполните вход в МТС Линк');
  const fetchChannels = async () => {
    const socket = new MTSChatSocket('wss://prod-ws-chat.mts-link.ru/v1', tokens.access);
    try { await socket.connect(); return await listChannels(socket); }
    finally { socket.close(); }
  };
  let items;
  try { items = await fetchChannels(); }
  catch (error) {
    if (!String(error?.message || error).includes('SSO-токен отклонён') || !tokens.refresh) throw error;
    const refreshed = await request('/accountUcaas/AccountUcaas.Refresh', { refreshToken: tokens.refresh });
    if (refreshed?.type !== 'Tokens' || !refreshed.value?.accessToken || !refreshed.value?.refreshToken)
      throw new Error('МТС Линк не вернул обновлённые токены');
    tokens = { signature, access: refreshed.value.accessToken, refresh: refreshed.value.refreshToken };
    items = await fetchChannels();
  }
  return { items, tokens };
}

export async function authorize(input) {
  if (input.settings?.base_url !== gateway)
    throw new Error('SSO поддерживается только для шлюза https://gw.mts-link.ru');
  if (input.action === 'channels') return channels(input);
  if (input.action === 'discover') return { choices: methods(await organizations(input.identity)) };
  if (input.action === 'prepare') {
    const items = await organizations(input.identity);
    const choices = methods(items);
    if (!choices.some(item => item.id === input.choice)) throw new Error('Способ входа изменился. Выберите организацию заново.');
    const index = input.choice.lastIndexOf(':');
    const organization = items.find(item => String(item.id) === input.choice.slice(0, index));
    const method = organization?.methods?.[Number(input.choice.slice(index + 1))];
    const value = method?.value || {};
    const query = new URLSearchParams({ email: input.identity, params: String(value.params || ''), returnUrl: callback });
    let path;
    if (method.type === 'SAMLLoginMethod') { path = '/sso/saml/login'; query.set('token', String(value.connectionToken || '')); }
    else if (method.type === 'OAuthLoginMethod') { path = '/sso/oauth/login'; query.set('id', String(value.clientId || '')); }
    else throw new Error('Неподдерживаемый способ SSO');
    return { authorization_url: gateway + path + '?' + query };
  }
  if (input.action === 'exchange') {
    if (typeof input.auth_code !== 'string' || !/^[\x21-\x7e]{1,16384}$/.test(input.auth_code))
      throw new Error('Некорректный код авторизации');
    const result = await request('/accountUcaas/AccountUcaas.LoginByAuthCode', { authCode: input.auth_code });
    if (result?.type !== 'Tokens') throw new Error('МТС Линк не вернул токены');
    const access = result.value?.accessToken, refresh = result.value?.refreshToken;
    if (![access, refresh].every(value => typeof value === 'string' && /^[\x21-\x7e]{8,32768}$/.test(value)))
      throw new Error('МТС Линк вернул некорректные токены');
    return { credentials: { access_token: access, refresh_token: refresh } };
  }
  throw new Error('Неизвестное действие авторизации');
}

if (process.argv[1]?.endsWith('/auth.mjs') || process.argv[1]?.endsWith('\\auth.mjs')) {
  let raw = '';
  for await (const chunk of process.stdin) {
    raw += chunk;
    if (raw.length > 262144) throw new Error('Запрос авторизации слишком велик');
  }
  try { process.stdout.write(JSON.stringify(await authorize(JSON.parse(raw)))); }
  catch (error) { process.stdout.write(JSON.stringify({ error: errorDetail(error).slice(0, 500) })); }
}

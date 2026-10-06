import { createHash } from 'node:crypto';

const CONTEXT_KEY = 'managed_pat';
const ROTATE_AFTER = 20 * 24 * 60 * 60 * 1000;
const TOKEN = /^[\x21-\x7e]{8,16384}$/;

const fingerprint = value => createHash('sha256').update(value).digest('hex');

function validState(value, initialToken) {
  return value && typeof value === 'object' && value.initial_sha256 === fingerprint(initialToken) &&
    typeof value.token === 'string' && TOKEN.test(value.token) &&
    typeof value.issued_at === 'string' && Number.isFinite(Date.parse(value.issued_at)) &&
    (value.pending_revoke === undefined || Array.isArray(value.pending_revoke) &&
      value.pending_revoke.every(id => typeof id === 'string' && /^[0-9]+$/.test(id)));
}

function endpoint(config, path) {
  const base = new URL(config.base_url);
  return `${base.origin}${base.pathname.replace(/\/$/, '')}${path}`;
}

async function responseJSON(response) {
  if (!response.ok || !(response.headers.get('content-type') || '').includes('json') ||
      Number(response.headers.get('content-length') || 0) > 65536) throw Error('PAT API unavailable');
  const body = await response.text();
  if (body.length > 65536) throw Error('PAT API response too large');
  return JSON.parse(body);
}

async function revokePending(config, state, client, fetchImpl) {
  const pending = state.pending_revoke || [];
  if (!pending.length) return false;
  const remaining = [];
  for (const id of pending) {
    try {
      const response = await fetchImpl(endpoint(config, `/rest/pat/latest/tokens/${id}`), {
        method: 'DELETE', redirect: 'manual', signal: AbortSignal.timeout(20000),
        headers: { Authorization: `Bearer ${state.token}` },
      });
      if (!response.ok && response.status !== 404) remaining.push(id);
    } catch { remaining.push(id); }
  }
  if (remaining.length !== pending.length) {
    state.pending_revoke = remaining;
    await client.setContext(CONTEXT_KEY, state);
  }
  return remaining.length > 0;
}

/** Load the encrypted application context and rotate a managed Data Center PAT before expiry. */
export async function managedPAT(config, client, verifyPath, fetchImpl = fetch, now = new Date()) {
  if (config.auth_type !== 'sso' || !config.managed_pat) return { config };
  const initial = config.managed_pat;
  const saved = await client.getContext(CONTEXT_KEY);
  const state = saved.found && validState(saved.value, initial) ? saved.value : {
    initial_sha256: fingerprint(initial), token: initial,
    issued_at: config.managed_pat_issued_at || now.toISOString(),
    id: config.managed_pat_id || '',
  };
  const active = { ...config, managed_pat: state.token };
  let rotationError = await revokePending(config, state, client, fetchImpl);
  if (now.getTime() - Date.parse(state.issued_at) < ROTATE_AFTER) return { config: active, rotationError };
  let replacement;
  let replacementID = '';
  let persisted = false;
  try {
    const issued = await responseJSON(await fetchImpl(endpoint(config, '/rest/pat/latest/tokens'), {
      method: 'POST', redirect: 'manual', signal: AbortSignal.timeout(20000),
      headers: { Authorization: `Bearer ${state.token}`, 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ name: 'AI Secretary', expirationDuration: 30 }),
    }));
    replacement = issued.rawToken;
    if (typeof replacement !== 'string' || !TOKEN.test(replacement)) throw Error('PAT response missing token');
    replacementID = issued.id == null ? '' : String(issued.id);
    const probe = await responseJSON(await fetchImpl(endpoint(config, verifyPath), {
      redirect: 'manual', signal: AbortSignal.timeout(20000),
      headers: { Authorization: `Bearer ${replacement}`, Accept: 'application/json' },
    }));
    if (!probe || probe.type === 'anonymous' || !(probe.userKey || probe.username || probe.key || probe.name || probe.accountId))
      throw Error('Replacement PAT verification failed');
    const next = { initial_sha256: fingerprint(initial), token: replacement,
      issued_at: now.toISOString(), id: replacementID,
      pending_revoke: [...(state.pending_revoke || []), ...(/^[0-9]+$/.test(state.id) ? [state.id] : [])] };
    await client.setContext(CONTEXT_KEY, next);
    persisted = true;
    active.managed_pat = replacement;
    rotationError = await revokePending(config, next, client, fetchImpl) || rotationError;
    return { config: active, rotationError };
  } catch {
    if (!persisted && replacement && /^[0-9]+$/.test(replacementID)) {
      await fetchImpl(endpoint(config, `/rest/pat/latest/tokens/${replacementID}`), {
        method: 'DELETE', redirect: 'manual', signal: AbortSignal.timeout(20000),
        headers: { Authorization: `Bearer ${replacement}` },
      }).catch(() => {});
    }
    return { config: active, rotationError: true };
  }
}

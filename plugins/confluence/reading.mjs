import { htmlText, pageID, displayPage } from './plugin.mjs';

export async function readPage(provider, parameters = {}) {
  const { url, offset = 0, limit = 16000, expected_version } = parameters;
  if (typeof url !== 'string' || url.length > 2048 ||
      !Number.isSafeInteger(offset) || offset < 0 ||
      !Number.isSafeInteger(limit) || limit < 100 || limit > 16000 ||
      offset > 0 && expected_version === undefined ||
      expected_version !== undefined && (typeof expected_version !== 'string' || !expected_version || expected_version.length > 256))
    return { status: 'invalid_arguments' };
  try {
    if (!pageID(url, provider.base) && !displayPage(url, provider.base))
      return { status: 'outside_connection', url };
  } catch {
    return { status: 'invalid_arguments' };
  }
  let result;
  try {
    result = await provider.page(url, { expand: 'body.storage,version,ancestors' });
  } catch {
    return { status: 'unavailable', url };
  }
  if (result.status !== 'available') return { status: result.status, url };
  const page = result.data;
  if (page?.type !== 'page' || !page.title || !page.version?.number || !page.version.when)
    return { status: 'unavailable', url };
  const version = String(page.version.number);
  if (expected_version !== undefined && version !== expected_version)
    return { status: 'changed', url, version };
  // Page directly rather than using the resource worker's 64 KiB excerpt.
  // Offsets count Unicode code points, including supplementary characters.
  const text = Array.from(htmlText(page.body?.storage?.value) || page.title);
  const end = Math.min(offset + limit, text.length);
  const has_more = end < text.length;
  return { status: 'available', url, title: page.title, version,
    updated_at: page.version.when, content: text.slice(offset, end).join(''),
    offset, total_characters: text.length, has_more, next_offset: has_more ? end : null };
}

export async function readingOperation(step, provider) {
  const output = structuredClone(step.input);
  output.context ??= {};
  output.context.tool_result = await readPage(provider, step.parameters);
  return output;
}

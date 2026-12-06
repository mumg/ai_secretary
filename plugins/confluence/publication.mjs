import { markdownToStorage } from "./markdown.mjs";
import { ConfluenceProvider, loadConfig } from "./plugin.mjs";
import { createSignedTransport, fetchWithSignal, withComponentCancellation } from "./sdk/index.mjs";
import { readingOperation } from "./reading.mjs";

export class PublicationError extends Error {
  constructor(message, { outcomeUnknown = false } = {}) {
    super(message);
    this.outcomeUnknown = outcomeUnknown;
  }
}
const numeric = (id) => typeof id === "string" && /^[1-9][0-9]{0,19}$/.test(id);
// Node parameters select a parent within the connection's configured space.
// An optional source-level root restricts the parent to that subtree.
export async function publishPage(provider, input, parameters = {}) {
  const config = provider.config;
  let space = String(config.publish_space_key || "");
  const parent = parameters.parent_page_id;
  const allowedRoot = String(config.publish_parent_page_id || "");
  const operation = parameters.operation || "upsert";
  const explicitID = parameters.page_id;
  const expectedVersion = parameters.expected_version;
  const title = input?.title;
  const content = input?.context?.body;
  if (space.length > 100)
    throw new PublicationError("Publication space is not configured");
  if (!numeric(parent))
    throw new PublicationError("Configure parent_page_id in the workflow node");
  if (allowedRoot && !numeric(allowedRoot))
    throw new PublicationError("Invalid configured publication root");
  if (
    !["upsert", "create", "update"].includes(operation) ||
    (explicitID !== undefined && !numeric(explicitID)) ||
    (explicitID !== undefined && operation === "create") ||
    (expectedVersion !== undefined &&
      (!Number.isSafeInteger(expectedVersion) || expectedVersion < 1))
  )
    throw new PublicationError(
      "Invalid publication operation or page revision",
    );
  if (
    typeof title !== "string" ||
    !title.trim() ||
    title.length > 255 ||
    typeof content !== "string" ||
    !content.trim() ||
    Buffer.byteLength(content) > 1024 * 1024
  )
    throw new PublicationError(
      "Publication requires envelope.title and context.body in Markdown within the size limit",
    );
  const parentResult = await provider.request(
    `/rest/api/content/${parent}?expand=space,ancestors`,
  );
  const parentPage = parentResult.data;
  if (
    parentResult.status !== "available" ||
    parentPage?.type !== "page" ||
    (space && parentPage.space?.key !== space) ||
    (allowedRoot &&
      parent !== allowedRoot &&
      !parentPage.ancestors?.some((p) => String(p.id) === allowedRoot))
  )
    throw new PublicationError(
      "Publication parent is unavailable or outside the configured destination",
    );
  space ||= String(parentPage.space?.key || "");
  if (!space || space.length > 100) throw new PublicationError("Publication space is unavailable");
  let existing;
  if (explicitID) {
    const found = await provider.request(
      `/rest/api/content/${explicitID}?expand=space,version,ancestors`,
    );
    if (found.status !== "available")
      throw new PublicationError("Page to update is unavailable");
    existing = found.data;
  } else {
    const query = new URLSearchParams({
      spaceKey: space,
      title: title.trim(),
      type: "page",
      status: "current",
      expand: "space,version,ancestors",
      limit: "2",
    });
    const found = await provider.request(`/rest/api/content?${query}`);
    if (found.status !== "available" || !Array.isArray(found.data?.results))
      throw new PublicationError(
        "Cannot determine whether the page already exists",
      );
    if (found.data.results.length > 1)
      throw new PublicationError(
        "Ambiguous page title in the configured space",
      );
    existing = found.data.results[0];
  }
  let method = "POST",
    path = "/rest/api/content";
  const body = {
    type: "page",
    title: title.trim(),
    space: { key: space },
    ancestors: [{ id: parent }],
    body: {
      storage: { value: markdownToStorage(content), representation: "storage" },
    },
  };
  if (!body.body.storage.value)
    throw new PublicationError("Markdown content is empty after conversion");
  if (existing) {
    if (operation === "create")
      throw new PublicationError(
        "Page already exists; choose update or create-or-update",
      );
    if (config.publish_allow_updates !== "true" && !(config.publish_allow_updates === undefined && parameters.allow_updates === true))
      throw new PublicationError(
        "Page updates are disabled for this connection",
      );
    if (
      !numeric(String(existing.id)) ||
      existing.type !== "page" ||
      existing.space?.key !== space ||
      String(existing.ancestors?.at(-1)?.id) !== parent
    )
      throw new PublicationError(
        "Existing page is outside the selected parent; it will not be moved or overwritten",
      );
    if (
      !Number.isSafeInteger(existing.version?.number) ||
      existing.version.number < 1 ||
      (expectedVersion !== undefined &&
        existing.version.number !== expectedVersion)
    )
      throw new PublicationError(
        "Page version conflict; refresh before publishing",
      );
    method = "PUT";
    path += `/${existing.id}`;
    body.id = String(existing.id);
    body.version = { number: existing.version.number + 1 };
  } else if (operation === "update" || expectedVersion !== undefined) {
    throw new PublicationError(
      "Page to update was not found under the selected parent",
    );
  }
  const url = new URL(
    provider.base.pathname.replace(/\/$/, "") + path,
    provider.base.origin,
  );
  let response;
  try {
    response = await provider.fetch(url, {
      method,
      headers: { ...provider.headers(), "Content-Type": "application/json" },
      body: JSON.stringify(body),
      redirect: "manual",
      signal: AbortSignal.timeout(30000),
    });
  } catch {
    throw new PublicationError(
      "Publication outcome is unknown; reconcile the operation before retrying",
      { outcomeUnknown: true },
    );
  }
  if (!response.ok) {
    if (response.status >= 500)
      throw new PublicationError(
        "Publication outcome is unknown; reconcile the operation before retrying",
        { outcomeUnknown: true },
      );
    throw new PublicationError(
      `Confluence publication rejected (HTTP ${response.status})`,
    );
  }
  let page;
  try {
    const text = await response.text();
    if (text.length > 2 * 1024 * 1024) throw Error();
    page = JSON.parse(text);
    if (!numeric(String(page.id)) || !Number.isInteger(page.version?.number))
      throw Error();
  } catch {
    throw new PublicationError(
      "Publication response is incomplete; reconcile the operation before retrying",
      { outcomeUnknown: true },
    );
  }
  return {
    id: String(page.id),
    version: page.version.number,
    parent_page_id: parent,
    operation: method === "POST" ? "created" : "updated",
    url: new URL(
      provider.base.pathname.replace(/\/$/, "") +
        `/pages/viewpage.action?pageId=${page.id}`,
      provider.base.origin,
    ).href,
  };
}

export async function publicationOperation(step, provider) {
  if (step.mode !== "live")
    throw new PublicationError(
      "External publication cannot execute in simulation",
    );
  const result = await publishPage(provider, step.input, step.parameters);
  const output = structuredClone(step.input);
  output.context.confluence_publication = {
    ...result,
    operation_id: step.operation_id,
  };
  return output;
}

export async function runPublicationWorker(
  common,
  configFile,
  {
    signal,
    connection = false,
    pause = (ms) => new Promise((resolve) => setTimeout(resolve, ms)),
  } = {},
) {
  const claim = createSignedTransport({
    ...common,
    resource: "workflowComponentClaim",
  });
  const complete = createSignedTransport({
    ...common,
    resource: "workflowComponentComplete",
  });
  while (!signal?.aborted) {
    let step;
    try {
      const config = await loadConfig(configFile);
      if (!connection && !config.publish_space_key) {
        await pause(3000);
        continue;
      }
      ({ step } = await claim({}, { signal }));
      if (!step) {
        await pause(1000);
        continue;
      }
      const operation = step.component?.endsWith(':read_page') ? readingOperation : publicationOperation;
      const output = await withComponentCancellation(step, common, signal, stepSignal =>
        operation(step, new ConfluenceProvider(config, fetchWithSignal(stepSignal))));
      // Retrying this acknowledgement never repeats the external write.
      await complete(
        {
          step_id: step.id,
          lease_token: step.lease_token,
          output,
          outputs: [0],
        },
        { signal },
      );
    } catch (error) {
      if (step && error instanceof PublicationError)
        await complete(
          {
            step_id: step.id,
            lease_token: step.lease_token,
            error: error.message,
            outcome_unknown: error.outcomeUnknown,
          },
          { signal },
        ).catch(() => {});
      await pause(3000);
    }
  }
}

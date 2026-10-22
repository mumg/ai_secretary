import test from "node:test";
import assert from "node:assert/strict";
import { ConfluenceProvider } from "./plugin.mjs";
import {
  publishPage,
  publicationOperation,
  PublicationError,
  runPublicationWorker,
} from "./publication.mjs";
import { markdownToStorage } from "./markdown.mjs";

const config = {
  base_url: "https://wiki.example.test/confluence",
  auth_type: "pat",
  personal_token: "synthetic-token",
  publish_space_key: "DEMO",
  publish_allow_updates: "true",
};
const parameters = { parent_page_id: "42" };
const envelope = () => ({
  date: null,
  source: { id: "demo" },
  sender: null,
  participants: [],
  title: "Synthetic document",
  original: {},
  context: { body: "# Synthetic heading\n\nSynthetic **content**" },
});
const response = (data, status = 200) =>
  new Response(JSON.stringify(data), {
    status,
    headers: { "content-type": "application/json" },
  });
function providerFor({ existing, parent, write, configuration = config } = {}) {
  const calls = [];
  const provider = new ConfluenceProvider(
    configuration,
    async (url, options) => {
      calls.push({ url: String(url), ...options });
      if (options.method)
        return write
          ? write(url, options)
          : response({
              id: existing?.id || "100",
              version: { number: (existing?.version.number || 0) + 1 },
            });
      if (String(url).includes("/42?"))
        return response(
          parent || {
            type: "page",
            id: "42",
            space: { key: "DEMO" },
            ancestors: [{ id: "7" }],
          },
        );
      if (new URL(url).searchParams.has("title"))
        return response({ results: existing ? [existing] : [] });
      if (existing) return response(existing);
      throw Error("Unexpected synthetic URL");
    },
  );
  return { provider, calls };
}
const existingPage = () => ({
  id: "100",
  type: "page",
  title: "Synthetic document",
  space: { key: "DEMO" },
  ancestors: [{ id: "7" }, { id: "42" }],
  version: { number: 3 },
});

test("node-configured parent, envelope title and Markdown body create a storage page", async () => {
  const { provider, calls } = providerFor();
  const input = envelope();
  input.context.parent_page_id = "99"; // Content cannot override node configuration.
  const output = await publicationOperation(
    { mode: "live", input, parameters, operation_id: "synthetic-operation" },
    provider,
  );
  const request = calls.find((c) => c.method === "POST");
  const body = JSON.parse(request.body);
  assert.equal(body.space.key, "DEMO");
  assert.equal(body.title, input.title);
  assert.deepEqual(body.ancestors, [{ id: "42" }]);
  assert.equal(body.body.storage.representation, "storage");
  assert.equal(
    body.body.storage.value,
    "<h1>Synthetic heading</h1>\n<p>Synthetic <strong>content</strong></p>",
  );
  assert.equal(output.context.confluence_publication.operation, "created");
  assert.equal(output.context.confluence_publication.parent_page_id, "42");
  assert.equal(
    output.context.confluence_publication.url,
    "https://wiki.example.test/confluence/pages/viewpage.action?pageId=100",
  );
  assert.equal(input.context.confluence_publication, undefined);
  const query = new URL(calls[1].url).searchParams;
  assert.equal(query.get("title"), input.title);
  assert.equal(query.get("spaceKey"), "DEMO");
});

test("matching title under the selected parent updates with the current revision", async () => {
  const { provider, calls } = providerFor({ existing: existingPage() });
  const output = await publishPage(provider, envelope(), parameters);
  const request = calls.find((c) => c.method);
  assert.equal(request.method, "PUT");
  assert.equal(
    request.url,
    "https://wiki.example.test/confluence/rest/api/content/100",
  );
  assert.equal(JSON.parse(request.body).version.number, 4);
  assert.equal(JSON.parse(request.body).body.storage.representation, "storage");
  assert.equal(output.operation, "updated");
});

test("explicit page ID supports rename; expected revision conflicts before writing", async () => {
  const { provider, calls } = providerFor({ existing: existingPage() });
  const input = envelope();
  input.title = "Synthetic renamed page";
  await assert.rejects(
    publishPage(provider, input, {
      ...parameters,
      page_id: "100",
      expected_version: 2,
    }),
    /version conflict/,
  );
  assert.equal(calls.filter((c) => c.method).length, 0);
  await publishPage(provider, input, {
    ...parameters,
    operation: "update",
    page_id: "100",
    expected_version: 3,
  });
  assert.equal(JSON.parse(calls.find((c) => c.method).body).title, input.title);
});

test("source scope and direct parent prevent overwriting or moving other pages", async () => {
  const cases = [
    { existing: { ...existingPage(), space: { key: "OTHER" } } },
    {
      existing: { ...existingPage(), ancestors: [{ id: "42" }, { id: "99" }] },
    },
    { parent: { type: "page", space: { key: "OTHER" } } },
    { configuration: { ...config, publish_parent_page_id: "9" } },
  ];
  for (const options of cases) {
    const { provider, calls } = providerFor(options);
    await assert.rejects(
      publishPage(provider, envelope(), parameters),
      /outside/,
    );
    assert.equal(calls.filter((c) => c.method).length, 0);
  }
  const { provider } = providerFor({
    configuration: { ...config, publish_parent_page_id: "7" },
  });
  await publishPage(provider, envelope(), parameters); // A configured subtree allows descendant parents.
});

test("explicit create/update modes never silently switch operation", async () => {
  for (const [options, operation, error] of [
    [{ existing: existingPage() }, "create", /already exists/],
    [{}, "update", /not found/],
    [
      {
        existing: existingPage(),
        configuration: { ...config, publish_allow_updates: "false" },
      },
      "upsert",
      /disabled/,
    ],
  ]) {
    const { provider, calls } = providerFor(options);
    await assert.rejects(
      publishPage(provider, envelope(), { ...parameters, operation }),
      error,
    );
    assert.equal(calls.filter((c) => c.method).length, 0);
  }
});

test("missing parent parameter is rejected before any HTTP request; simulation never writes", async () => {
  const { provider, calls } = providerFor();
  await assert.rejects(publishPage(provider, envelope()), /workflow node/);
  await assert.rejects(
    publicationOperation(
      { mode: "simulation", input: envelope(), parameters },
      provider,
    ),
    PublicationError,
  );
  assert.equal(calls.length, 0);
});

test("a lost write response is uncertain and never automatically retried", async () => {
  let writes = 0;
  const { provider } = providerFor({
    write: () => {
      writes++;
      throw Error("synthetic transport failure");
    },
  });
  await assert.rejects(
    publishPage(provider, envelope(), parameters),
    (error) => error.outcomeUnknown === true,
  );
  assert.equal(writes, 1);
});

test("a Confluence version conflict is a known rejected write", async () => {
  const { provider } = providerFor({
    existing: existingPage(),
    write: () => response({}, 409),
  });
  await assert.rejects(
    publishPage(provider, envelope(), parameters),
    (error) => !error.outcomeUnknown && /409/.test(error.message),
  );
});

test("Markdown converts rich content to XML storage, including code and images", () => {
  const storage = markdownToStorage(
    '# Synthetic\n\n**Bold** *italic* ~~removed~~ `inline`\n\n- First\n- Second\n\n> Quoted\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n\n[Reference](https://example.test/?a=1&b=2)\n\n![Diagram](https://example.test/image.png)\n\n```js\nconst value = "<tag> & ]]>";\n```',
  );
  for (const value of [
    "<h1>Synthetic</h1>",
    "<strong>Bold</strong>",
    "<em>italic</em>",
    '<span style="text-decoration: line-through;">removed</span>',
    "<code>inline</code>",
    "<ul>",
    "<blockquote>",
    "<table>",
    "<th>A</th>",
    'href="https://example.test/?a=1&amp;b=2"',
    '<ac:image ac:alt="Diagram"><ri:url ri:value="https://example.test/image.png" /></ac:image>',
    '<ac:structured-macro ac:name="code">',
    '<ac:parameter ac:name="language">javascript</ac:parameter>',
    '<![CDATA[const value = "<tag> & ]]]]><![CDATA[>";',
  ])
    assert.ok(storage.includes(value), value);
  assert.ok(
    markdownToStorage("    synthetic code\n").includes(
      '<ac:structured-macro ac:name="code">',
    ),
  );
});

test("Markdown cannot inject raw storage macros or executable HTML", () => {
  const storage = markdownToStorage(
    '<script>synthetic()</script>\n\n<ac:structured-macro ac:name="html">unsafe</ac:structured-macro>\n\n[Unsafe](javascript:alert(1))\n\n\u0001Synthetic & text',
  );
  assert.ok(!storage.includes("<script>"));
  assert.ok(!storage.includes("<ac:structured-macro"));
  assert.ok(!storage.includes('href="javascript:'));
  assert.ok(!storage.includes("\u0001"));
  assert.ok(storage.includes("Synthetic &amp; text"));
});

test("publication uses an ordinary connection and resolves the parent's space", async () => {
  const configuration = {
    base_url: config.base_url,
    auth_type: "pat",
    personal_token: "synthetic-token",
  };
  const { provider, calls } = providerFor({ configuration });
  const result = await publishPage(provider, envelope(), parameters);
  assert.equal(result.id, "100");
  const write = calls.find((c) => c.method === "POST");
  assert.equal(JSON.parse(write.body).space.key, "DEMO");
  const denied = providerFor({ configuration, existing: existingPage() });
  await assert.rejects(
    publishPage(denied.provider, envelope(), parameters),
    PublicationError,
  );
  const allowed = providerFor({ configuration, existing: existingPage() });
  await publishPage(allowed.provider, envelope(), {
    ...parameters,
    allow_updates: true,
  });
  const restricted = providerFor({
    configuration: { ...configuration, publish_allow_updates: "false" },
    existing: existingPage(),
  });
  await assert.rejects(
    publishPage(restricted.provider, envelope(), {
      ...parameters,
      allow_updates: true,
    }),
    PublicationError,
  );
});

test("ordinary connection worker claims publication without source settings", async () => {
  const { mkdtemp, writeFile, rm } = await import("node:fs/promises");
  const { tmpdir } = await import("node:os");
  const { join } = await import("node:path");
  const directory = await mkdtemp(join(tmpdir(), "synthetic-publication-"));
  const file = join(directory, "config.json");
  await writeFile(
    file,
    JSON.stringify({
      base_url: config.base_url,
      auth_type: "pat",
      personal_token: "synthetic-token",
    }),
  );
  const controller = new AbortController();
  const originalFetch = globalThis.fetch;
  let claims = 0,
    writes = 0,
    completed;
  globalThis.fetch = async (url, options = {}) => {
    if (String(url).includes("workflow:component-claim")) {
      claims++;
      return response({
        step: {
          id: "synthetic-step",
          lease_token: "synthetic-lease",
          operation_id: "synthetic-operation",
          mode: "live",
          input: envelope(),
          parameters,
        },
      });
    }
    if (String(url).includes("workflow:component-complete")) {
      completed = JSON.parse(options.body);
      controller.abort();
      return response({ accepted: true });
    }
    if (options.method === "POST") {
      writes++;
      return response({ id: "100", version: { number: 1 } });
    }
    if (String(url).includes("/42?"))
      return response({
        type: "page",
        id: "42",
        space: { key: "DEMO" },
        ancestors: [],
      });
    return response({ results: [] });
  };
  try {
    await runPublicationWorker(
      {
        baseUrl: "https://api.example.test",
        pluginId: "synthetic-connection",
        secret: "a".repeat(64),
      },
      file,
      {
        connection: true,
        signal: controller.signal,
        pause: async () => {
          throw Error("Unexpected worker pause");
        },
      },
    );
    assert.equal(claims, 1);
    assert.equal(writes, 1);
    assert.equal(completed.output.context.confluence_publication.id, "100");
  } finally {
    globalThis.fetch = originalFetch;
    await rm(directory, { recursive: true, force: true });
  }
});

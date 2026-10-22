const test = require("node:test");
const assert = require("node:assert/strict");
const load = () => import("../workflow-editor/prompt-chat.mjs");
const event = (value) => `data: ${JSON.stringify(value)}\r\n\r\n`;
function response(chunks) {
  return new Response(
    new ReadableStream({
      start(c) {
        for (const chunk of chunks) c.enqueue(chunk);
        c.close();
      },
    }),
    { headers: { "content-type": "text/event-stream" } },
  );
}
test("workflow chat streams before completion and preserves split UTF-8 and SSE boundaries", async () => {
  const { readWorkflowChatStream } = await load();
  let release;
  const gate = new Promise((resolve) => (release = resolve));
  const encoded = new TextEncoder().encode(
    event({ type: "progress", text: "Уточните страницу", received_chars: 70 }),
  );
  let streamed = false;
  const body = new ReadableStream({
    async start(c) {
      for (let i = 0; i < encoded.length; i++)
        c.enqueue(encoded.slice(i, i + 1));
      await gate;
      c.enqueue(
        new TextEncoder().encode(
          event({
            type: "complete",
            proposal: { ready: false, questions: ["ID?"] },
          }),
        ),
      );
      c.close();
    },
  });
  const result = await readWorkflowChatStream(
    new Response(body, { headers: { "content-type": "text/event-stream" } }),
    (e) => {
      if (e.type === "progress") {
        assert.equal(e.text, "Уточните страницу");
        streamed = true;
        release();
      }
    },
  );
  assert.ok(streamed);
  assert.deepEqual(result.questions, ["ID?"]);
});
test("workflow chat rejects error events, HTTP errors, truncated or non-stream replies", async () => {
  const { readWorkflowChatStream } = await load();
  await assert.rejects(
    readWorkflowChatStream(
      response([
        new TextEncoder().encode(
          event({ type: "error", message: "Черновик изменился", status: 409 }),
        ),
      ]),
      () => {},
    ),
    /Черновик изменился/,
  );
  await assert.rejects(
    readWorkflowChatStream(response([]), () => {}),
    /Поток прервался/,
  );
  await assert.rejects(
    readWorkflowChatStream(
      new Response('{"detail":"Нет модели"}', { status: 422 }),
      () => {},
    ),
    /Нет модели/,
  );
  await assert.rejects(
    readWorkflowChatStream(new Response("{}"), () => {}),
    /не вернул поток/,
  );
});

// SSE uses replacement snapshots: a model fallback can restart its provisional text.
export async function readWorkflowChatStream(response, onEvent) {
  if (!response.ok) {
    const error = await response.json().catch(() => ({}));
    throw new Error(error.detail || `Ошибка запроса (${response.status})`);
  }
  if (
    !response.headers.get("content-type")?.includes("text/event-stream") ||
    !response.body
  ) {
    throw new Error("Сервер не вернул поток ответа");
  }
  const reader = response.body.getReader(),
    decoder = new TextDecoder();
  let buffer = "",
    complete;
  function frame(text) {
    const data = text
      .split(/\r?\n/)
      .filter((line) => line.startsWith("data:"))
      .map((line) => line.slice(5).trimStart())
      .join("\n");
    if (!data) return;
    const event = JSON.parse(data);
    if (event.type === "error") throw new Error(event.message || "Ошибка LLM");
    if (event.type === "complete") complete = event.proposal;
    onEvent(event);
  }
  try {
    for (;;) {
      const { value, done } = await reader.read();
      buffer += decoder.decode(value, { stream: !done });
      if (buffer.length > 8 * 1024 * 1024)
        throw new Error("Ответ LLM слишком велик");
      let boundary;
      while ((boundary = /\r?\n\r?\n/.exec(buffer))) {
        frame(buffer.slice(0, boundary.index));
        buffer = buffer.slice(boundary.index + boundary[0].length);
      }
      if (done) break;
    }
    if (buffer.trim()) frame(buffer);
    if (!complete)
      throw new Error(
        "Поток прервался до завершения ответа. Повторите сообщение.",
      );
    return complete;
  } catch (error) {
    await reader.cancel().catch(() => {});
    throw error;
  } finally {
    reader.releaseLock();
  }
}

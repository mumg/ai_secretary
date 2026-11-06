import { layout } from "./engine.mjs";
self.onmessage = (event) => {
  try {
    self.postMessage({ result: layout(event.data.xml, event.data.options) });
  } catch (error) {
    self.postMessage({ error: String(error.message).slice(0, 500) });
  }
};

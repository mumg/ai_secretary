import { runToolWorker, ToolInputError } from "../../plugin-sdk/tools.mjs";
import { createSignedTransport } from "../../plugin-sdk/index.mjs";

export function handlers(execute) {
  const run =
    (operation) =>
    async (args, context = {}) => {
      let data;
      if (args.file_id) {
        if (context.workspace)
          data = (await context.workspace.read(args.file_id)).toString(
            "base64",
          );
        else data = context.binaryInputs?.[args.file_id]?.data_base64;
        if (!data) throw new ToolInputError("Input file was not supplied");
      }
      let result;
      try {
        result = await execute(
          {
            editor_id: "diagram",
            operation,
            arguments: { ...args, ...(data ? { data_base64: data } : {}) },
            step_id: context.stepId,
            lease_token: context.leaseToken,
          },
          { signal: context.signal },
        );
      } catch (error) {
        if (error.status === 422) throw new ToolInputError(error.message);
        error.outcomeUnknown = false;
        throw error;
      }
      if (result.error) throw new ToolInputError(result.error);
      if (operation === "inspect")
        return {
          text: JSON.stringify(result),
          truncated: result.next_offset !== null,
          next_offset: result.next_offset,
          pages: result.pages,
        };
      if (operation === "preview")
        return { preview_output: { format: "pages", pages: result.pages } };
      const { data_base64, ...metadata } = result;
      return { ...metadata, binary_output: { data_base64 } };
    };
  return {
    create_drawio: run("create"),
    edit_drawio: run("edit"),
    layout_drawio: run("layout"),
    inspect_drawio: run("inspect"),
    preview_drawio: run("preview"),
    export_png: run("export"),
  };
}
if (process.env.SECRETARY_PLUGIN_ID) {
  const transport = {
    baseUrl: process.env.SECRETARY_PLUGIN_BASE_URL,
    pluginId: process.env.SECRETARY_PLUGIN_ID,
    secret: process.env.SECRETARY_PLUGIN_SECRET,
  };
  runToolWorker({
    transport,
    handlers: handlers(
      createSignedTransport({
        ...transport,
        resource: "editorExecute",
        maxAttempts: 1,
      }),
    ),
    onError: (error) =>
      console.error(
        JSON.stringify({ event: "Editor tool failed", error_type: error.name }),
      ),
  }).catch(() => {
    process.exitCode = 1;
  });
}

# Tool catalog integration

Behavioral requirements: [tool catalog](../requirements/tool-catalog.md),
[calendars and conferences](../requirements/meeting-planning.md).

A package or source capability can declare `tools` (up to 64). Each declaration
uses `tools.schema.json` and needs the existing `workflow.execute` permission.
IDs must be unique across `tools` and `workflow_components` in that scope.
Capabilities own their declarations; undeclared package tools are not inherited.
A configured source publishes each tool as `<plugin_instance_id>:<tool_id>`.

`input_schema` and `output_schema` describe JSON objects. `instructions` explain
when to use the tool, required evidence, ambiguity, error recovery, and effects.
`examples` contain an `arguments` object validated against `input_schema`.
`side_effects` and `idempotent` are execution properties, not authorization.

A tool is automatically a workflow component with the same ID and version.
Its arguments are node parameters, its result is `context.tool_result`, and it
has one continuation output. Workflow expressions such as
`=context.review_answer.values.0.calendar_id` are resolved before invocation and
validated against the input schema. The result must match `output_schema`;
plugins cannot change other envelope fields.

Use `runToolWorker` from `tools.mjs` in the plugin entrypoint, alongside source
synchronization. Supply the normal signed transport configuration and handlers:

```js
void runToolWorker({
  transport: { baseUrl, pluginId, secret },
  handlers: {
    lookup: async (arguments_, { operationId, signal }) => {
      return { status: 'available', value: await lookup(arguments_.key, signal) };
    },
  },
  signal,
  onError: () => log('Tool execution failed'),
});
```

`operationId` is stable across delivery recovery. Use it for provider idempotency
or a persistent local receipt. A handler error is conservatively reported as an
unknown outcome unless `error.outcomeUnknown=false` explicitly proves that no
external action was attempted. Never retry writes after a lost response. The SDK
retries completion of the same result, without rerunning its handler. Plugins
must not log arguments, results, tokens, or private source content.

The protocol is the existing signed `workflow:component-claim` and
`workflow:component-complete`. This lets direct LLM calls and saved workflows use
the same leases, audit, cancellation, and outcome reconciliation. Interactive
execution frames do not create saved definitions or enable automations.

Core catalog endpoints: `GET /api/v1/tools`, `GET /api/v1/tools/search?q=...`.
Search combines exact/lexical matching with embedding cosine similarity when
available. Index cache keys include the current embedding profile and full
contract digest; disabled sources are filtered before retrieval.

## Files managed by the host

A tool handler receives `{operationId, stepId, leaseToken, signal}`. The latter
lease fields can be passed to `createSignedTransport` resources `filesList`,
`filesRead`, and `filesWrite` as `{step_id, lease_token, ...}`. The installation
needs `files.read` or `files.write` respectively. Read/list require an active
operation as well; writing additionally requires a side-effecting tool.

- `filesList`: optional `offset`; returns `items`, `next_offset`, `storage`
  (granted project IDs/names and default project) and, if present, the current
  operation's `operation_file` receipt.
- `filesRead`: `file_id`; returns metadata and `data_base64` for the plugin.
  Do not forward base64 to the model; return structured content or metadata.
- `filesWrite`: `filename`, `data_base64`, optional `destination` (`temporary`
  or `project`) and `project_id`. Without destination the host applies the
  configured default. Returns metadata including `id` and `download_url`.

A repeated write for the same step returns the existing receipt. Check
`operation_file` before regenerating output. Deleted receipts cannot be reused
to recreate files. Paths are never accepted; temporary files and project
folders are owned by the host, outside the read-only plugin sandbox.

See [file requirements](../requirements/plugins/microsoft-office.md) and
[the OpenAPI contract](../backend/internal/contracts/plugin-openapi.json).

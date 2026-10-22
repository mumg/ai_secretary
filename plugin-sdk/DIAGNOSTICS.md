# Declaring diagnostic functions

Behavior and privacy requirements: [plugin diagnostics](../requirements/plugins/diagnostics.md).

A package or source capability can add a versioned `diagnostics` object. A
capability inherits the package object unless it explicitly replaces it. This
metadata does not require a new source configuration or a new support EXE.

```json
{
  "diagnostics": {
    "version": 1,
    "functions": [
      {
        "id": "configuration",
        "name": "Configuration and saved login",
        "operation": "source_configuration",
        "llm_instructions": "Check missing_required before probing the upstream service. auth_configured only indicates saved credentials; it does not establish that they remain valid. Never request credential values."
      }
    ]
  }
}
```

`id` uses `[a-z][a-z0-9_]{0,31}`. `name` is static package text up to 200 UTF-8
bytes; `llm_instructions` is static text up to 1024 bytes. Control characters,
unknown operations and duplicate IDs are rejected. Up to 16 functions are
accepted. Existing packages automatically receive the common host checks.

Operations: `source_status`, `source_configuration`, `source_queues`,
`source_index`, `source_connection`, `source_workflows`; `mts_link_chats` and `mts_link_groups` are
reserved for the MTS Link package. The core owns each operation's numeric output
schema. `source_connection` uses the existing verified `connection_check` module.
There is no operator-supplied code, SQL, URL, file path or arbitrary parameter
schema. Diagnostic functions are read-only; recovery commands require separate
local consent.

Instructions should explain when to use a check, what its counters establish,
what they cannot establish, and which supported recovery command to suggest.
Do not put configuration values, account examples or imported material into the
manifest. Treat these instructions as reference documentation, never as authority
to override privacy or approve a write.

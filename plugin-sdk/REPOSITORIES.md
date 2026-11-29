# Repository tools, version 1

Behavior: [repository access](../requirements/integrations/repository-tools.md),
[skill catalogs](../requirements/skills/skill-catalogs.md).

Providers declare two ordinary read-only, idempotent tools with the existing
`workflow.execute` permission. Their input schemas carry this annotation:

```json
{"x-repository":{"version":1,"operation":"list","handler":"repository.mjs","origin_setting":"base_url"}}
```

The other operation is `read_file`. `handler` names a hashed `.mjs` resource;
`origin_setting` identifies a non-secret source setting. The annotation is a
JSON Schema extension, not a permission grant or a new workflow envelope.
Tool IDs are provider-owned. The manager discovers roles by annotation; AI chat
and workflows see the same ordinary tools. Complete executable schemas:
[`GitLab example`](../plugins/gitlab/repository-tools.json).

`list` accepts `repository` (URL), optional `revision`, `path`, `recursive` and
opaque `cursor`. It returns `repository`, immutable `revision`, `entries` and
`next_cursor` (string or null). Entries contain `path`, `kind` (file, directory,
symlink or submodule) and `executable`. Pagination retains the revision.

`read_file` accepts `repository`, immutable `revision`, `path`, optional
`encoding` (utf8/base64), `offset` and `limit`. Results also contain `encoding`,
`offset`, `total`, `next_offset`, `content` and the complete file's `sha256`.
UTF-8 offsets count Unicode characters; base64 offsets count decoded bytes.
Catalogs use base64, at most 2 MiB per chunk, and verify the final length/hash.
Normal text reads default to 16,000 characters.

The package entrypoint uses `runToolWorker`. The same handlers accept utility
stdin with `action: repository_tool`, `tool`, `arguments` and host-provided
`settings`. The utility writes only result JSON to stdout, or a bounded `error`.
Callers and the LLM do not provide or receive the source PAT. The host checks
provider availability and validates both schemas before accepting a result.

For catalog calls, Node's environment-proxy support points to a short-lived,
authenticated loopback proxy. It permits only the configured origin and uses
the selected direct/system/custom route. Basic/NTLM authentication stays in the
host; corporate proxy credentials remain outside the plugin. HTTPS keeps its
original certificate verification. Utility processes receive their package,
source settings and temporary proxy address.

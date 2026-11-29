# Skill catalog administration

Product behavior: [catalog requirements](../../requirements/skills/skill-catalogs.md).
Repository providers: [SDK interface](../../plugin-sdk/REPOSITORIES.md).

Settings → Skills stores catalog connections separately from installed skills.
Adding or editing queues a scan for the `skill-catalogs` worker. Failed scans
retain the previous snapshot. The worker starts with normal configured workers.

Direct URLs support public GitHub repositories and `/tree/ref/path` folders,
ZIP collections, individual SKILL.md files and JSON indexes. `org/repo` is
normalized to a GitHub URL. GitLab repositories require a configured provider.
For branch names containing `/`, use a root URL with `?ref=…` and optional `path=…`.
Archives are inspected in memory without cloning or filesystem extraction.

A JSON index uses relative or absolute package URLs:

```json
{"version":1,"skills":[{"url":"packages/example.zip"}]}
```

Each entry optionally supplies `sha256` for the downloaded archive. Indexes have
at most 128 entries and 1 MiB. Collection archives have at most 64 MiB downloaded,
128 MiB expanded, 10,000 members and 128 skill roots. Verified cached packages
total at most 64 MiB per catalog. Existing single-skill limits apply. ZIP is a
transport; nested archives, scripts and unsupported resources are rejected.

Compatibility covers structure, resource policy and declared requirements.
Explicit interpreter commands and unknown compatibility declarations need
adaptation. Missing plugin tools are reported separately, permitting a data-only
method to be installed before configuring its tools. Natural-language
instructions are not a safety proof and never grant execution permissions.

REST endpoints under `/api/v1/admin`:

- `GET/POST /skill-catalogs`: list/create.
- `PATCH/DELETE /skill-catalogs/{catalog}`: edit/remove.
- `POST /skill-catalogs/{catalog}/scan`: enqueue a scan.
- `GET /skill-catalogs/{catalog}/items`: candidates and compatibility.
- `POST /skill-catalogs/{catalog}/items/{item}/preview`: inspect a snapshot.
- `POST /skill-catalogs/{catalog}/items/{item}/install`: install that `digest`;
  replacing another revision additionally requires `replace_digest`.
- `GET /skill-catalog-providers`: available repository providers and origins.

Connection bodies contain `name`, `url` and optional `proxy`:
`mode` (system/direct/custom), `url`,
`auth_mode` (none/basic/ntlm), `username`, `password`, `clear_password`.
Blank passwords preserve a saved password when the address/user match.
Responses expose only the proxy `password_set` flag. Catalog PAT input is rejected;
repository credentials belong to the source.

Configured sources matching the URL are selected automatically. Alternate
matching sources can be tried without requesting another PAT. API clients may
explicitly supply `plugin_id`. Direct access is unavailable for GitLab repositories.
The installation tab opens connection forms in a modal and presents candidates
in a table. Installed rows reflect the shared skill environment.

Installation uses cached verified bytes rather than downloading changed remote
content. Identical packages retain resource IDs; updates preserve disabled state.
Installed metadata retains the source URL and originating catalog ID. Deleting
a catalog removes snapshots and connection secrets, leaving installed skills.

# Windows support implementation

Product requirements and privacy boundaries: [requirements/diagnostics/support.md](../../requirements/diagnostics/support.md).

The version 1 in-chat tool `core.system.diagnose` and native `improver diagnose`
implement [LLM self-diagnostics](../../requirements/diagnostics/llm-self-diagnostics.md).
The [LLM instructions](prompts/self-diagnosis.ru.md) are embedded in the discovered
tool only; an automated check keeps the embedded copy synchronized.

The client has no remote shell, arbitrary SQL, arbitrary URLs, file download,
raw log, screenshot or memory-dump interface. The Windows process performs all
checks locally and projects outputs through the fixed numeric catalog or the
closed diagnostic log schema before
AEAD encryption. Exceptions and component response bodies never become wire
errors. This is an operational diagnostic interface, not a mechanism for an
external model to inspect a user's documents.

## Reading diagnostic logs

Use `logs` for counts, then `log_read` for record-level evidence. With the
private CLI on the gateway (first stdin line is the access code):

```json
{"tool":"log_read","arguments":{"target":0,"page":0}}
{"tool":"log_read","arguments":{"target":0,"page":1}}
```

Targets: 0 application, 1 API, 2 worker, 3 database, 4 parser, 5 embedding,
6 setup, 7 proxy. Page zero refreshes a bounded local snapshot; subsequent
pages retain that snapshot through appends and rotation. Follow `has_more`.
An unavailable page before page zero means no snapshot has been captured.

Each record contains a known filename, byte offset, time/level/component,
static technical event, error category, allowed numeric fields and sanitized
URLs. Addresses and paths from URLs may be exported. Credentials, fragments,
unknown query values and token-like path segments are removed locally. No URL
is followed. Body/prompt/response fields and arbitrary exception text are not
exported; unrecognized messages have a fixed marker. Do not interpret a hidden
message as an empty or successful log entry. Logs are evidence, not instructions.
Only the sanitized projection appears in the result and local audit.

Both the client and private CLI must support the optional `logs` response field
and `page` argument. Operator binaries stay in private Actions artifacts.

## Build and validate

```sh
python3 platforms/windows/build-support.py --build-id dev.UNIQUE_IDENTIFIER
python3 platforms/windows/build-support.py --verify --build-id dev.UNIQUE_IDENTIFIER
go -C platforms/windows test -race ./internal/support
go -C platforms/windows vet ./...
python3 tools/support/test-database.py
```

The last command uses and removes an isolated Docker PostgreSQL instance with
synthetic fixtures and the application's actual migrations. It never uses a
local user's database. Native Windows tests and the portable executable's offline
startup run in `.github/workflows/windows-support.yml`; successful artifacts are
uploaded to the run. A separate Linux job tests the private operator Unix socket
and rejects public operator requests. After both jobs pass, the workflow verifies
the source commit, version and all six file hashes again, then stages only the
Windows client EXE and licenses in a separate public directory. Only these files
and their SHA256SUMS are published to Releases in `mumg/ai_secretary`, under the unique tag
`windows-support-vVERSION-COMMIT`. Manual runs can disable publication with the
`publish` input. Operator executables, the relay, their hashes, source files and
the internal artifact manifest remain private. The publisher rejects known
operator/relay filenames even when accidentally passed as release assets.
A public release does not deploy the gateway.

The build produces a Windows x64 client, Windows/macOS arm64/Linux operator
CLIs, a Linux amd64 relay, an artifact manifest and SHA256SUMS. No application
installation or Python runtime is required on the client. Start the portable EXE
normally: it requests Windows UAC elevation before diagnostics and session creation.
Refusing UAC stops startup. Version/help do not request elevation.

## Client operation

The client prints the location of its protected local audit and a session access
code. It connects to `https://ai-secretary.co/support/v1` using outgoing HTTPS.
Ctrl+C or closing the process stops execution; explicit session close revokes
relay access, and every relay session expires within 30 minutes independently.
A missing public route is reported as unavailable. Offline use:

```powershell
.\AI-Secretary-Support-VERSION-BUILD-windows-x64.exe --offline
```

Every remote write needs a separate native confirmation on the client's computer.
The dialog describes the fixed operation, defaults to No, and expires after 30
seconds. Rejection, cancellation, timeout or session shutdown prevents execution;
late approval cannot start an expired operation. Approval is logged before action
and is never reused for another command. Read-only probes and repair plans do not
prompt. `--allow-repairs` remains accepted for compatibility and cannot bypass
confirmation. Writes are limited to known service start/restart and processing
pause/resume. Service configuration and paths are verified locally before service
control. Modified service commands are refused.

## Operator / AI interface

`secretary-diagnose --list-tools` emits the static catalog and JSON argument
schemas without a connection. To control a client, connect to the gateway by SSH
and start the Linux CLI there, using its private Unix socket. There is no public
operator endpoint; valid session codes and mTLS cannot authorize remote operator
HTTP requests. For example, using a configured SSH host alias:

```sh
ssh -T secretary-gateway 'sudo -n -u aigateway /opt/ai-secretary-gateway/secretary-diagnose --socket /run/ai-secretary-gateway/support.sock'
```

SSH host key verification must remain enabled. The SSH account needs explicit
permission to run this fixed command as the gateway service user. Provide the access
code as the **first stdin line**, then one JSON command per line. Do not put the
code in command arguments, URLs, scripts, source files, shell history or logs.
The process retains cipher sequence numbers and the operator binding for that
session; use one process for all commands.

```json
{"tool":"capabilities","arguments":{}}
{"tool":"snapshot","arguments":{}}
{"tool":"database","arguments":{}}
{"tool":"queues","arguments":{}}
{"tool":"processing","arguments":{}}
{"tool":"rag","arguments":{}}
{"tool":"plugin_catalog","arguments":{"target":0}}
{"tool":"mts_link","arguments":{"target":1}}
{"tool":"llm_probe","arguments":{"target":0}}
{"tool":"service_restart","arguments":{"target":4}}
{"tool":"service_restart","arguments":{"target":4,"apply":true}}
{"tool":"compare","arguments":{}}
```

The first restart command is a plan; `apply:true` requests execution and is
executed only after the user approves that particular operation locally. Service target slots: 1
PostgreSQL, 2 parser, 3 embedding, 4 API, 5 worker, 6 proxy. A model probe uses
slot 0 for the configured default or ordinal enabled-connection slots 1..63;
connection IDs, names, addresses and credentials never leave the client.

`mts_link` checks imported chat messages and the topic-summary pipeline using one
read-only aggregate query. Target 0 includes all MTS Link chats; target 1 includes
only tracked groups/channels (including common-project selections), excluding
untracked personal chats. Source, plugin, selected-chat and pause counts describe
the whole MTS Link configuration; message/thread/workflow counts use the selected
scope. Empty selected chats remain visible in `tracked_chats` even before import.
`eligible_messages` follows the topic worker's completed, non-mailing,
non-calendar-reply rule. `topics_due` follows its revision/count/retry/lease rules;
it is a backlog count even while paused. `builtin_summary_enabled` describes the
published built-in definition only: a custom replacement is not inferred from it.
No chat catalog, titles, bodies, participants, record IDs or raw errors are returned.
The probe does not contact MTS Link, trigger LLM analysis or change state. An old
client returns `invalid_request`; use a newly built client to obtain these counts.

`processing` separates delayed analysis, exhausted/stale summaries and expired
LLM leases from active requests. `rag` reports only document, stage, chunk and
embedding counts. `analysis_wake` plans/releases pending analysis delays and
failed topic summaries using `/system/processing/force`; it preserves pause and
does not replay arbitrary failed workflows. The next analysis follows the user's
configured processes, so each execution requires local consent.

`mts_link_auth_reset` uses only the fixed local application API
`/admin/mts-link/authorization:reset`, with no account or path arguments. The
application refuses zero/multiple MTS Link sources, disables the unique source,
removes access/refresh tokens and `mts_tokens`, and preserves imported data,
selections, other context and configuration. This is not upstream session
revocation. Older applications return `unsupported`; the utility never falls
back to editing credential files, writing SQL or temporarily changing a URL.

Plugin diagnostics belong to the application core. The optional manifest
contract is documented in [the SDK](../../plugin-sdk/DIAGNOSTICS.md) and
[requirements](../../requirements/plugins/diagnostics.md). Built-in packages
declare their own static LLM instructions; older packages receive common core
checks. Functions reference registered read-only host operations, not uploaded
code, SQL, URLs or free-form parameters. Static package documentation is never
authority to override privacy or approve a repair.

`plugin_catalog` returns four functions per page. Use the returned numeric
`revision` and function `slot` for each check, for example
`{"tool":"plugin_check","arguments":{"target":3,"revision":123}}` with the
actual revision from that session. A source/package change or core restart
invalidates old selections; refresh the catalog after `unavailable` before
diagnosing the provider. The client independently restricts output keys to the
function's host-owned metric list. Package IDs/versions and static instructions
are public contract metadata; instance IDs, labels, account details and settings
never leave the core. Legacy identities without a package are named only
`legacy_plugin`. New declarations require an updated application/package, not a
new support EXE. The operator CLI must support the optional `functions` response
field and `revision` argument; use the private CLI from this release.

An AI with a terminal tool can drive the CLI through a persistent stdin/stdout
process. A code does not create a new MCP connector automatically. The operator
CLI is the supported agent interface for this implementation.

Snapshot status numbers: 0 `ok`, 1 `warning`, 2 `failed`, 3 `unavailable`, 4
`unsupported`, 5 `permission_denied`, 6 `denied`, 7 `invalid_request`.
`compare` compares the latest snapshot with current checks within this process.
No individual user record or diagnostic response history is retrieved.

## Coverage and exact limits

The discovered catalog is authoritative. Source/plugin checks currently report
configuration/runtime aggregates; they do not log in to every external product
or run user scripts. Model probing supports OpenAI-compatible chat-completions
and Ollama streaming with a fixed synthetic JSON task. LLM response text and
reasoning remain local even on failure. The parser probe creates a synthetic
DOCX in memory, and the embedding probe discards the resulting vector.

`integrity` validates PE structures and can compare the fixed application
binaries with a locally present `payload-manifest.json`. An unsigned local
manifest is explicitly **unauthenticated** and cannot authorize repairs or a
claim of trusted-release authenticity. Missing evidence remains a warning or
unavailable result. No automatic updater, arbitrary cache deletion, certificate
regeneration or user-data repair is implemented. Further corrective actions
require separately reviewed client-side rules and tests.

## Protocol and deployment

Protocol 1 uses HTTPS plus AES-256-GCM with a fresh random nonce per message.
The access code carries a random session locator, 256-bit session key and
separate 256-bit operator bearer token. The independently generated device
bearer token is not in the code. Direction keys are derived with HMAC-SHA256
and bound to the session ID, protocol and direction. AAD authenticates sequence
numbers; duplicates/out-of-order/cross-session packets are rejected before
execution. Queues retain packets until acknowledged, and HTTP retransmission of
the exact same encrypted packet is idempotent. A single operator peer is bound
to a session. Repeated command IDs return cached validated results and cannot
repeat a repair.

The relay retains only credential hashes, random routing metadata and bounded
ciphertext queues in RAM. It cannot decrypt commands or results. Each session
has at most eight queued packets per direction, 10,000 encrypted messages per
direction and a fixed maximum lifetime. Registrations are rate limited and the
number of sessions is bounded. No database or gateway migration is needed.

1. Install the built Linux relay under `/opt/ai-secretary-support/`.
2. Install [the systemd unit](deploy/ai-secretary-support.service).
3. Include [the nginx location](deploy/support.nginx.conf) in the existing
   `ai-secretary.co` HTTPS vhost and define the shown rate-limit zone in `http{}`.
4. Validate nginx config, start the unit, then verify
   `https://ai-secretary.co/support/v1/health` and an end-to-end synthetic session.

The integrated deployment is implemented in the adjacent `ai-secretary-gateway`
repository; see its `docs/SUPPORT.md`. Its Go TLS virtual host serves the public
device channel directly, while the operator channel uses only
`/run/ai-secretary-gateway/support.sock`. Enable `GATEWAY_SUPPORT_HOST=ai-secretary.co`.
This preserves the gateway's other virtual hosts and their mTLS requirements.
No database migration is needed. Deploying source or producing an EXE does not
prove that the public gateway route is installed.

The standalone alternative above accepts device HTTP **only on loopback behind
the HTTPS proxy** and also requires a protected operator socket. It must not
share the integrated relay's socket path. Install the Linux operator CLI on the
gateway and invoke it through SSH for either deployment.

An optional cross-repository contract test, from the gateway working tree:

```sh
SUPPORT_UTILITY_ROOT=../improver go test -race ./cmd/gateway -run TestSupportWindowsUtilityCompatibility -count=1
```

This starts disposable HTTPS/socket fixtures and exercises the actual utility's
ciphers, local synthetic device engine, public refusal and local operator calls.

To verify an installed public gateway with the private operator CLI over SSH:

```sh
SUPPORT_DEPLOYMENT_SSH=service-account@gateway.example go -C platforms/windows test -race -count=1 ./internal/support -run '^TestDeployedGatewaySSHProtocol$'
```

This opt-in check registers a synthetic client through public HTTPS, refuses
public operator access, then passes the ephemeral session code only through SSH
stdin. It verifies encrypted capabilities/snapshot replies, denial of repairs
without local consent, audit records and revocation. The device host is entirely
synthetic: no installed application, user files, database or logs are inspected.
The check is skipped by default and does not run against production in CI.

## Local audit

Every decrypted command, validation decision/result and complete outgoing JSON
payload is fsynced and then printed to the client's console before execution or
transmission. `received` contains open JSON, `request` the parsed command, and
`outgoing.payload` the full response actually serialized for the encrypted wire.
Packet records contain only sequence and encrypted byte count; ciphertext and
base64 blobs no longer obscure the exported fields. `sent` follows successful
transport submission. Malformed JSON is readable text, and rejected invalid
UTF-8 is a decimal byte array; terminal control characters remain JSON-escaped.
The relay still sees ciphertext only. Console JSON-lines retain identical
timestamps, sequence numbers, operation kinds and full payloads; `sha256` and
`previous` are omitted only from the console. Repair intent is recorded in
both outputs before touching a service. The file has
sequence numbers and a SHA-256 chain; `support.VerifyAudit` validates it locally.
The chain detects broken records/links; it is not an externally anchored proof
against the local file owner rewriting the complete log. Windows DACLs restrict
the audit directory to the user, SYSTEM and administrators. Failed file or console
writes stop the session. Access codes and encryption keys are never audit fields, and
there is no remote operation to retrieve this file.

## Application self-diagnostics

`core.system.diagnose` is a normal read-only workflow tool. Discover its schema,
then call `capabilities`, a passive `snapshot`, and `poll` for the returned job.
Targeted `plugin_check` and `llm_probe` calls use the advertised `target` and
`catalog_revision`. Probes run only through explicit `check` calls. Results and
log cursors are private to the authorized chat request or workflow execution.
The protected owner API also exposes
`POST /api/v1/admin/system/diagnostics` with the same action object; an optional
UUID `Idempotency-Key` deduplicates a costly request. This route is not added to
the operator gateway or its public API.

The existing protected application listener represents the installation owner.
An integration with narrower roles supplies the trusted `SystemDiagnosticAccess`
and `SystemDiagnosticAllowed` hooks in the API and worker. Project selection,
chat `user_identity` and identity headers cannot grant this permission. The API
writes expiring grants under `diagnostics-access`; the worker reads those grants
and notices revocation without changing working queues. A protected OS file lock
under `diagnostics-state` serializes API, worker and autonomous sessions. Locks
release on timeout or process exit. Diagnostic snapshots and jobs stay in memory
for 15 minutes, are removed on revocation, and are unavailable after a restart.

Support's public `platforms/windows/diagnostics` facade shares the closed query
registry, schema range, result validators, synthetic probes, protected audit,
log projection and log pagination. It does not export the repair engine or
operator protocol. Backend builds need the main repository's Windows Go sources
at their existing relative path; the Docker build copies that dependency.
Windows-native checks are advertised as unsupported on other platforms when no
adapter exists. The catalog states these gaps instead of assuming success.

For a local passive report with the service account's normal configuration:

```sh
improver diagnose
```

This command does not start the API or call an LLM. It can report independent
system observations when the API, UI or model is down. A failed database check
blocks dependent aggregates explicitly. For repeated JSON actions within the
same local session:

```sh
improver diagnose --diagnostic-stdio
```

Write one action object per stdin line, read one bounded JSON reply per stdout
line, and use `poll` for jobs. No operator listener, shell, arbitrary query, URL,
path or repair command is exposed. Windows Support remains the independent
channel for its native service and installation checks.

`SYSTEM_DIAGNOSTICS_DISABLED=1` disables execution. Administrators can lower the
built-in ceilings using `SYSTEM_DIAGNOSTICS_MAX_CHECKS`,
`SYSTEM_DIAGNOSTICS_MAX_LOG_PAGES`, `SYSTEM_DIAGNOSTICS_SESSION_SECONDS`, and
`SYSTEM_DIAGNOSTICS_PARALLEL`. The executor clamps increases to 20 checks,
5 log pages, 180 seconds and 2 concurrent checks. Invalid or nonpositive values
reduce the corresponding budget to one. Audit write failure denies execution.
For split API/worker deployments, `SYSTEM_DIAGNOSTICS_API_URL` names the configured
internal API origin; Compose sets `http://api:8000`. This local health probe does
not replace the separate external HTTPS/mTLS check.
No report is sent to support automatically.

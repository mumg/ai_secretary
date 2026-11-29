# Skills and plugin tools

Behavioral requirements: [external skills](../requirements/skills/skills.md).
This feature uses server migration 0102. Skills are data packages; plugin
runtimes supply executable capabilities through the normal tool catalog.

## Package layout

An example is in [examples/skills/presentation-style](examples/skills/presentation-style).
Its `SKILL.md` has a YAML header with `name` (lowercase ASCII words separated by
hyphens, at most 64 characters) and `description` (at most 1024 characters).
Markdown after the header contains the method. Additional header fields are
preserved as JSON metadata; they are not installation instructions or grants.

```
SKILL.md
secretary.json
references/style.md
assets/theme.json
assets/icon.png
```

`secretary.json` optionally lists portable tool dependencies:

```json
{"tools":[{"package_id":"office","tool_id":"create_presentation"}]}
```

The host resolves these pairs to configured plugin instance IDs and current
input/output schemas. Multiple instances remain candidates for the chat to
choose using the user's request. Arbitrary catalog tools, including MCP tools,
can also be discovered by the skill's instructions; the sidecar currently
resolves packaged-plugin dependencies only.

Build the example archive from the repository root:

```sh
python3 - <<'PY'
from pathlib import Path
from zipfile import ZipFile, ZIP_DEFLATED
root = Path('plugin-sdk/examples/skills/presentation-style')
Path('dist').mkdir(exist_ok=True)
with ZipFile('dist/presentation-style.zip', 'w', ZIP_DEFLATED) as z:
    for file in sorted(root.rglob('*')):
        if file.is_file():
            z.write(file, file.relative_to(root).as_posix())
PY
```

Open Settings → Skills, select the archive, inspect its instructions and
missing tools, then install it. Ask AI chat: `Используй $presentation-style
для презентации по этим материалам`. Install the Microsoft Office plugin separately in Settings → Plugins; it does
not need a source connection. No network package manager runs during skill import.

## API and progressive loading

- `GET /api/v1/admin/skills`: installed metadata and dependency status.
- `POST /api/v1/admin/skills/packages?preview=true`: inspect raw uploaded bytes.
- `POST /api/v1/admin/skills/packages`: install the same bytes. For replacement,
  supply `replace_digest` from preview's `existing.digest`. Conflicting updates
  return 409; an identical package retains resource IDs.
- `GET`, `PATCH {"enabled":false}`, `DELETE /api/v1/admin/skills/{skill}`:
  inspect, enable/disable, remove.
- `GET /api/v1/admin/skill-files/{id}`: authenticated attachment download.

The LLM uses `core.skills.search` for metadata, `core.skills.read` for method
and resource inventory, and `core.skills.read_file` for paginated text.
Resource records use `id`; pass that value in the `file_id` argument of the
reader or plugin tool. Binary contents never enter the model prompt. Active
instructions are pinned by skill ID and digest; updating or disabling a skill
invalidates that instruction context on the next model step.

For an image block, pass the resource ID in the tool's nested `file_id` field.
A binary processor receives only those bytes in `execution.binaryInputs`, with
no file API or filesystem access. A legacy plugin with `files.read` uses the same signed `files:read` API as for its own
files, with the current execution lease. The host additionally checks that
this exact resource ID appears in that invocation's arguments and that the
skill is enabled. Plugins cannot list the skill store or modify its bytes.
The Office plugin accepts PNG/JPEG image resources; other template/resource
formats require a tool whose contract supports them.

Package contents live in the application's PostgreSQL database, not an
extracted executable directory. The installer caps packages and stored data,
rejects ambiguous paths and symlinks, and never invokes package scripts.

Script files, executable resources and nested archives are rejected, rather
than installed as text. Catalog downloads use the same validation and installer.
See [catalog administration](../docs/integrations/skill-catalogs.md) and the
[repository tool interface](REPOSITORIES.md).

## MWS presentation package

The ready-to-install skill source is in
[skills/mts-presentation](../skills/mts-presentation/SKILL.md).
Behavior and font limitations are described in
[the requirements](../requirements/skills/mts-presentation-skill.md).
Build its ordinary ZIP from the repository root using the explicit resource
set below. Original reference PPTX/font archives may be present alongside the
skill during authoring; do not include them in the installation package.

```sh
python3 - <<'PY'
from pathlib import Path
from zipfile import ZipFile, ZIP_DEFLATED
root = Path('skills/mts-presentation')
files = [root / 'SKILL.md', root / 'secretary.json']
files += sorted((root / 'assets').rglob('*'))
files += sorted((root / 'references').rglob('*'))
files = [p for p in files if p.is_file()]
assert len(files) <= 128
assert all(p.stat().st_size <= 16 << 20 for p in files)
assert sum(p.stat().st_size for p in files) <= 32 << 20
Path('dist').mkdir(exist_ok=True)
with ZipFile('dist/mts-presentation.zip', 'w', ZIP_DEFLATED) as archive:
    for file in files:
        archive.write(file, file.relative_to(root).as_posix())
PY
```

Example chat request: `Используй $mts-presentation: подготовь презентацию
по этим материалам и сохрани во временную папку.`

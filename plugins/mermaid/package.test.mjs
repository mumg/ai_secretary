import { test } from "node:test";
import assert from "node:assert/strict";
import { existsSync } from "node:fs";
import { mkdtemp, rm } from "node:fs/promises";
import path from "node:path";
import { tmpdir } from "node:os";
import { fileURLToPath } from "node:url";
import { spawnSync } from "node:child_process";

const here = path.dirname(fileURLToPath(import.meta.url));
const bundle = path.join(here, "dist/plugin.cjs");

test("built plugin renders with reads restricted to the entrypoint and no rendering network", () => {
  assert.ok(
    existsSync(bundle),
    "Run npm run build before package verification",
  );
  const script = `
    globalThis.fetch = () => {throw Error('Unexpected network access');};
    async function main() {
      const {handlers} = require(${JSON.stringify(bundle)});
      const sources=['flowchart TD\\nA[Start] --> B[Finish]', 'C4Context\\nPerson(user, \"Пользователь\")\\nSystem(app, \"Система\")\\nRel(user, app, \"Запрос\")', 'gantt\\ndateFormat YYYY-MM-DD\\nsection Этап\\nПодготовка :2026-01-01, 2d'];
      let result;for(const source of sources) result=await handlers().preview_mermaid({source});
      const page = result.preview_output.pages[0];
      const bytes = Buffer.from(page.data_base64, 'base64');
      console.log(JSON.stringify({format:result.preview_output.format, key:page.key,
        width:result.width, height:result.height, signature:bytes.toString('ascii',1,4)}));
    }
    main().catch(error => {console.error(error.message); process.exitCode=1;});
  `;
  const env = { ...process.env };
  delete env.SECRETARY_PLUGIN_ID;
  const child = spawnSync(
    process.execPath,
    ["--permission", `--allow-fs-read=${bundle}`, "--eval", script],
    { env, encoding: "utf8", timeout: 30000, maxBuffer: 65536 },
  );
  assert.equal(
    child.status,
    0,
    child.stderr?.slice(-2000) || child.error?.message,
  );
  const result = JSON.parse(child.stdout.trim());
  assert.equal(result.format, "pages");
  assert.equal(result.key, "diagram");
  assert.equal(result.signature, "PNG");
  assert.ok(result.width > 0 && result.height > 0);
});

test("installable archive has only declared files, matching hashes and the plugin version", async (t) => {
  const directory = await mkdtemp(
    path.join(tmpdir(), "synthetic-mermaid-package-"),
  );
  t.after(() => rm(directory, { recursive: true, force: true }));
  const output = path.join(directory, "mermaid.secretary-plugin");
  const check = `
import hashlib, json, sys, zipfile
from pathlib import Path
sys.path.insert(0, sys.argv[1])
from build_plugin import build
output = Path(sys.argv[2])
build(output)
with zipfile.ZipFile(output) as archive:
    assert archive.testzip() is None
    manifest = json.loads(archive.read('manifest.json'))
    package = json.loads((Path(sys.argv[1]) / 'package.json').read_text())
    assert manifest['version'] == package['version']
    assert manifest['kind'] == 'tools' and manifest['file_transport'] == 'binary'
    assert manifest['source_mode'] == 'on_demand'
    assert manifest['permissions'] == ['workflow.execute']
    assert manifest['tools'][0]['preview_format'] == 'pages'
    assert set(archive.namelist()) == {'manifest.json', *manifest['sha256']}
    assert archive.read(manifest['icon']).startswith(bytes([137,80,78,71,13,10,26,10]))
    for name, digest in manifest['sha256'].items():
        assert hashlib.sha256(archive.read(name)).hexdigest() == digest
    notices = archive.read('dist/THIRD_PARTY_NOTICES.txt').decode()
    for text in ['mermaid@12.3.0', 'Mozilla Public License', 'SIL OPEN FONT LICENSE', 'Plugin SDK']:
        assert text in notices, text
print('verified')
`;
  const child = spawnSync("python3", ["-c", check, here, output], {
    encoding: "utf8",
    timeout: 30000,
  });
  assert.equal(child.status, 0, child.stderr);
  assert.equal(child.stdout.trim(), "verified");
});

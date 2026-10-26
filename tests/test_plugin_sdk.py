"""Built-in archives must embed the same standalone SDK used in development."""
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
import zipfile

ROOT = Path(__file__).resolve().parents[1]


class PluginSDKTests(unittest.TestCase):
    def test_address_book_provider_sdk(self):
        subprocess.run(["node", "--test", str(ROOT / "plugin-sdk/address-book.test.mjs")], check=True, capture_output=True)

    def test_all_source_packages_embed_the_canonical_sdk(self):
        canonical = (ROOT / "plugin-sdk/index.mjs").read_bytes()
        license_text = (ROOT / "plugin-sdk/LICENSE").read_bytes()
        with tempfile.TemporaryDirectory() as directory:
            for directory_path in ("plugins/confluence", "plugins/jira", "plugins/gitlab", "plugins/mts_link", "plugins/mr_workflow", "extensions/tasks_tabs_new_services"):
                directory_source = ROOT / directory_path
                plugin = directory_source.name
                with self.subTest(plugin=plugin):
                    archive = Path(directory) / f"{plugin}.secretary-plugin"
                    subprocess.run([sys.executable, str(directory_source / "build_plugin.py"), "--output", str(archive)], check=True, capture_output=True)
                    with zipfile.ZipFile(archive) as package:
                        self.assertEqual(package.read("sdk/index.mjs"), canonical)
                        self.assertEqual(package.read("sdk/LICENSE"), license_text)
                        manifest = json.loads(package.read("manifest.json"))
                        for name, digest in manifest["sha256"].items():
                            self.assertEqual(hashlib.sha256(package.read(name)).hexdigest(), digest)
                        self.assertNotIn(b"../../../plugin-sdk", package.read("sdk/index.mjs"))
                        if plugin == "confluence":
                            unpacked = Path(directory) / "confluence-runtime"
                            package.extractall(unpacked)
                            script = """
import assert from 'node:assert/strict';
import {markdownToStorage} from './markdown.mjs';
import {publicationOperation} from './publication.mjs';
assert.equal(markdownToStorage('# Synthetic\\n\\n**Content**'), '<h1>Synthetic</h1>\\n<p><strong>Content</strong></p>');
assert.equal(typeof publicationOperation, 'function');
"""
                            subprocess.run(["node", "--input-type=module", "-e", script], cwd=unpacked, check=True, capture_output=True)



if __name__ == "__main__":
    unittest.main()

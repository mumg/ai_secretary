"""Bundled Office builds resolve the platform's actual npm launcher."""
import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch
import zipfile

ROOT = Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location('builtin_plugins', ROOT / 'scripts/build_builtin_plugins.py')
BUILDER = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(BUILDER)


class BundledOfficeLauncherTests(unittest.TestCase):
    def test_resolved_launcher_is_used_for_install_and_build(self):
        for platform, launcher, resolved in (
            ('nt', 'npm.cmd', r'C:\Program Files\nodejs\npm.cmd'),
            ('posix', 'npm', '/opt/synthetic/bin/npm'),
        ):
            with self.subTest(platform=platform), tempfile.TemporaryDirectory() as directory:
                calls = []
                def run(command, **kwargs):
                    calls.append(command)
                    if command[0] == BUILDER.sys.executable:
                        output = Path(command[command.index('--output') + 1])
                        content = b'synthetic Office runtime'
                        manifest = {'id': 'microsoft_office', 'version': '1.0.0',
                                    'sha256': {'runtime.cjs': hashlib.sha256(content).hexdigest()}}
                        with zipfile.ZipFile(output, 'w') as archive:
                            archive.writestr('runtime.cjs', content)
                            archive.writestr('manifest.json', json.dumps(manifest))
                    return subprocess.CompletedProcess(command, 0)
                with patch.object(BUILDER, 'PLUGINS', ('microsoft_office',)), \
                     patch.object(BUILDER, 'os', SimpleNamespace(name=platform)), \
                     patch.object(BUILDER.shutil, 'which', return_value=resolved) as which, \
                     patch.object(BUILDER.subprocess, 'run', side_effect=run):
                    BUILDER.build(Path(directory))
                which.assert_called_once_with(launcher)
                self.assertEqual(calls[:2], [
                    [resolved, 'ci', '--ignore-scripts', '--no-audit', '--no-fund'],
                    [resolved, 'run', 'build'],
                ])
                metadata = json.loads((Path(directory) / 'plugins.json').read_text(encoding='utf-8'))
                self.assertEqual(metadata[0]['id'], 'microsoft_office')

    def test_missing_npm_fails_before_invoking_a_child(self):
        with tempfile.TemporaryDirectory() as directory, \
             patch.object(BUILDER, 'PLUGINS', ('microsoft_office',)), \
             patch.object(BUILDER.shutil, 'which', return_value=None), \
             patch.object(BUILDER.subprocess, 'run') as run:
            with self.assertRaisesRegex(RuntimeError, 'npm is required'):
                BUILDER.build(Path(directory))
            run.assert_not_called()


if __name__ == '__main__':
    unittest.main()

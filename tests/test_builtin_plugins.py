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
    def test_office_package_preserves_unicode_with_windows_default_encoding(self):
        original_read_text = Path.read_text
        def windows_read_text(path, encoding=None, errors=None, **kwargs):
            return original_read_text(path, encoding=encoding or 'cp1252', errors=errors, **kwargs)
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            office = root / 'plugins/office'
            for name in ('dist/plugin.cjs', 'dist/build-info.json', 'dist/THIRD_PARTY_NOTICES.txt', 'dist/resvg.wasm', 'dist/Arimo.ttf',
                         'assets/icon.png', 'assets/NOTICE.md'):
                path = office / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_bytes(b'synthetic payload')
            license_path = root / 'plugin-sdk/LICENSE'
            license_path.parent.mkdir(parents=True)
            license_path.write_bytes(b'synthetic license')
            tools = [{'id': 'extract_text', 'description': '\u041f\u0440\u043e\u0432\u0435\u0440\u043a\u0430 \u0442\u0435\u043a\u0441\u0442\u0430'}]
            (office / 'tools.json').write_text(json.dumps(tools, ensure_ascii=False), encoding='utf-8')
            spec = importlib.util.spec_from_file_location('office_packager', ROOT / 'plugins/office/build_plugin.py')
            packager = importlib.util.module_from_spec(spec)
            with patch.object(Path, 'read_text', windows_read_text):
                spec.loader.exec_module(packager)
                with patch.object(packager, 'HERE', office), patch.object(packager, 'ROOT', root):
                    output = root / 'office.secretary-plugin'
                    packager.build(output)
            with zipfile.ZipFile(output) as archive:
                manifest = json.loads(archive.read('manifest.json'))
                self.assertEqual(manifest['id'], 'microsoft_office')
                self.assertEqual(manifest['label'], 'Office')
                self.assertEqual(manifest['runtime_files'], ['dist/resvg.wasm', 'dist/Arimo.ttf'])
                for name in manifest['runtime_files']:
                    self.assertEqual(hashlib.sha256(archive.read(name)).hexdigest(), manifest['sha256'][name])
                self.assertEqual(manifest['tools'], tools)
                self.assertEqual(json.loads(archive.read('tools.json')), tools)

    def test_resolved_launcher_is_used_for_install_and_build(self):
        for platform, launcher, resolved in (
            ('nt', 'npm.cmd', r'C:\Program Files\nodejs\npm.cmd'),
            ('posix', 'npm', '/opt/synthetic/bin/npm'),
        ):
            with self.subTest(platform=platform), tempfile.TemporaryDirectory() as directory:
                obsolete = Path(directory) / "mr_workflow.secretary-plugin"
                obsolete.write_bytes(b"retired workflow package")
                old_office = Path(directory) / "microsoft_office.secretary-plugin"
                old_office.write_bytes(b"previous Office package")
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
                with patch.object(BUILDER, 'PLUGINS', ('office',)), \
                     patch.object(BUILDER, 'os', SimpleNamespace(name=platform)), \
                     patch.object(BUILDER.shutil, 'which', return_value=resolved) as which, \
                     patch.object(BUILDER.subprocess, 'run', side_effect=run):
                    BUILDER.build(Path(directory))
                self.assertFalse(obsolete.exists())
                self.assertFalse(old_office.exists())
                which.assert_called_once_with(launcher)
                self.assertEqual(calls[:2], [
                    [resolved, 'ci', '--ignore-scripts', '--no-audit', '--no-fund'],
                    [resolved, 'run', 'build'],
                ])
                metadata = json.loads((Path(directory) / 'plugins.json').read_text(encoding='utf-8'))
                self.assertEqual(metadata[0]['id'], 'microsoft_office')
                self.assertEqual(metadata[0]['file'], 'office.secretary-plugin')

    def test_missing_npm_fails_before_invoking_a_child(self):
        with tempfile.TemporaryDirectory() as directory, \
             patch.object(BUILDER, 'PLUGINS', ('office',)), \
             patch.object(BUILDER.shutil, 'which', return_value=None), \
             patch.object(BUILDER.subprocess, 'run') as run:
            with self.assertRaisesRegex(RuntimeError, 'npm is required'):
                BUILDER.build(Path(directory))
            run.assert_not_called()


class CompleteDesktopBundleTests(unittest.TestCase):
    def test_every_current_plugin_is_in_the_desktop_catalog(self):
        available = {path.parent.name for path in (ROOT / 'plugins').glob('*/build_plugin.py')}
        self.assertEqual(set(BUILDER.PLUGINS), available)
        self.assertEqual(len(BUILDER.PLUGINS), len(available))

    def test_every_local_skill_is_packaged_with_valid_resources(self):
        spec = importlib.util.spec_from_file_location('builtin_skills', ROOT / 'scripts/build_builtin_skills.py')
        skills = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(skills)
        available = {path.parent.name for path in (ROOT / 'skills').glob('*/SKILL.md')}
        with tempfile.TemporaryDirectory() as directory:
            destination = Path(directory)
            skills.build(destination)
            manifest = json.loads((destination / 'skills.json').read_text(encoding='utf-8'))
            self.assertEqual({item['id'] for item in manifest}, available)
            self.assertEqual(len(manifest), len(available))
            for item in manifest:
                package = destination / item['file']
                self.assertEqual(hashlib.sha256(package.read_bytes()).hexdigest(), item['sha256'])
                with zipfile.ZipFile(package) as archive:
                    source = ROOT / 'skills' / item['id']
                    expected = {p.relative_to(source).as_posix() for p in source.rglob('*')
                                if p.is_file() and not any(part.startswith('.') for part in p.relative_to(source).parts)}
                    self.assertEqual(set(archive.namelist()), expected)
                    for name in expected:
                        self.assertEqual(archive.read(name), (source / name).read_bytes())


if __name__ == '__main__':
    unittest.main()

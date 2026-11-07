"""Build-host checks. No Python code is shipped in the Windows payload."""
import importlib.util
import json
from pathlib import Path
import subprocess
import shutil
import struct
import tempfile
import unittest
from unittest.mock import patch
import zipfile

ROOT = Path(__file__).resolve().parents[3]
spec = importlib.util.spec_from_file_location('windows_build', ROOT / 'platforms/windows/build.py')
builder = importlib.util.module_from_spec(spec)
spec.loader.exec_module(builder)

class InstallerBuildTests(unittest.TestCase):
    def test_windows_icon_contains_real_256_pixel_image(self):
        data = (ROOT / 'platforms/windows/assets/secretary.ico').read_bytes()
        reserved, kind, count = struct.unpack_from('<HHH', data)
        self.assertEqual((reserved, kind), (0, 1))
        sizes = []
        for index in range(count):
            width, height, _, _, planes, depth, length, offset = struct.unpack_from('<BBBBHHII', data, 6 + 16 * index)
            size = (width or 256, height or 256)
            self.assertGreaterEqual(offset, 6 + 16 * count)
            self.assertLessEqual(offset + length, len(data))
            image = data[offset:offset + length]
            self.assertEqual(image[:8], b'\x89PNG\r\n\x1a\n')
            self.assertEqual(struct.unpack_from('>II', image, 16), size)
            self.assertEqual((planes, depth), (1, 32))
            sizes.append(size)
        self.assertIn((256, 256), sizes, 'electron-builder requires a 256x256 ICO image')

    def test_version_mismatch_names_root_and_affected_metadata(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            for name in ('version', 'platforms/macos/package.json', 'platforms/macos/package-lock.json',
                         'platforms/light-desktop/package.json', 'platforms/light-desktop/package-lock.json',
                         'backend/pyproject.toml', 'backend/internal/server/llm_fix_manifest.json',
                         'platforms/windows/installer.iss'):
                target = root / name
                target.parent.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(ROOT / name, target)
            (root / 'version').write_text('0.0.0\n', encoding='utf-8')
            with patch.object(builder, 'ROOT', root):
                with self.assertRaises(RuntimeError) as error:
                    builder.validate_version()
            message = str(error.exception)
            self.assertIn("version='0.0.0'", message)
            for name in ('platforms/macos/package.json', 'platforms/macos/package-lock.json',
                         'platforms/light-desktop/package.json', 'platforms/light-desktop/package-lock.json',
                         'backend/pyproject.toml', 'backend/internal/server/llm_fix_manifest.json',
                         'platforms/windows/installer.iss'):
                self.assertIn(name, message)

    def test_version_validation_precedes_downloads_and_payload_changes(self):
        with patch.object(builder, 'validate_version', side_effect=RuntimeError('mismatch')), \
                patch.object(builder, 'verified_download') as download, \
                patch.object(builder.shutil, 'rmtree') as remove:
            with self.assertRaisesRegex(RuntimeError, 'mismatch'):
                builder.build(cross=True)
            download.assert_not_called()
            remove.assert_not_called()

    def test_desktop_package_with_cp1252_default_file_encoding(self):
        read_text = Path.read_text

        def windows_read_text(path, encoding=None, errors=None):
            return read_text(path, encoding=encoding or 'cp1252', errors=errors)

        with tempfile.TemporaryDirectory() as tmp:
            output = Path(tmp) / 'Сборка'
            desktop = output / 'electron/win-unpacked'
            desktop.mkdir(parents=True)
            (desktop / 'AI Secretary.exe').write_bytes(b'electron-test-executable')
            payload = output / 'payload'
            with patch.object(Path, 'read_text', windows_read_text), \
                    patch.object(builder, 'OUT', output), \
                    patch.object(builder.shutil, 'which', return_value='npm.cmd'), \
                    patch.object(builder.subprocess, 'run') as run:
                builder.desktop_copy(payload)
            run.assert_called_once()
            self.assertIn('electron-builder', run.call_args.args[0])
            args = run.call_args.args[0]
            self.assertEqual(Path(args[args.index('--config') + 1]),
                             builder.ROOT / 'platforms/windows/electron-builder.cjs')
            self.assertEqual((payload / 'desktop/AI Secretary.exe').read_bytes(), b'electron-test-executable')

    def test_archive_traversal_is_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            archive = Path(tmp) / 'bad.zip'
            with zipfile.ZipFile(archive, 'w') as file:
                file.writestr('../outside.txt', 'bad')
            with self.assertRaises(ValueError):
                builder.extract(archive, Path(tmp) / 'output')
            self.assertFalse((Path(tmp) / 'outside.txt').exists())

    def test_download_hash_is_checked(self):
        with tempfile.TemporaryDirectory() as tmp:
            source = Path(tmp) / 'source'
            source.write_bytes(b'corrupt download')
            with self.assertRaises(ValueError):
                builder.verified_download(dict(filename='runtime.zip', url=source.as_uri(), sha256='0'*64), Path(tmp) / 'cache')
            self.assertFalse((Path(tmp) / 'cache/runtime.zip').exists())

    def test_payload_contains_native_helper_and_no_python(self):
        original_run = subprocess.run
        compiles = []
        def run(command, **kwargs):
            if command[:2] == ['go', 'build']:
                compiles.append(command)
                output = Path(command[command.index('-o') + 1])
                output.parent.mkdir(parents=True, exist_ok=True)
                output.write_bytes(b'native-test-executable')
                return subprocess.CompletedProcess(command, 0)
            return original_run(command, **kwargs)
        with tempfile.TemporaryDirectory() as tmp:
            payload = Path(tmp) / 'payload'
            payload.mkdir()
            with patch.object(builder, 'OUT', Path(tmp)), patch.object(builder.subprocess, 'run', side_effect=run), patch.object(builder.subprocess, 'check_output', return_value='module test\n'):
                builder.source_copy(payload)
            self.assertTrue((payload / 'setup/secretary-setup.exe').is_file())
            self.assertTrue((payload / 'backend/improver.exe').is_file())
            self.assertTrue((payload / 'parser/document-parser.exe').is_file())
            self.assertTrue((payload / 'backend/web/downloads/ai-secretary-extension.zip').is_file())
            self.assertTrue((payload / 'third_party/windows-setup/go-modules.txt').is_file())
            self.assertEqual(len(compiles), 3)
            plugins = json.loads((payload / 'plugins/plugins.json').read_text(encoding='utf-8'))
            self.assertEqual({item['id'] for item in plugins}, {'jira_resources', 'confluence_resources',
                'mts_link_meetings', 'gitlab_resources', 'microsoft_office', 'plantuml', 'mermaid', 'drawio'})
            skills = json.loads((payload / 'plugins/skills.json').read_text(encoding='utf-8'))
            self.assertEqual({item['id'] for item in skills}, {'mts-presentation', 'merge-request-review', 'mts-arch-c4', 'mts-arch-adr', 'mts-arch-ops', 'skill-creator'})
            for item in plugins + skills:
                self.assertTrue((payload / 'plugins' / item['file']).is_file())
            self.assertFalse(list(payload.rglob('*.py')))
            self.assertFalse((payload / 'python').exists())
        self.assertNotIn('python', json.loads((ROOT / 'platforms/windows/vendor.json').read_text()))

if __name__ == '__main__':
    unittest.main()

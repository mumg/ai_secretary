import subprocess
import json
import plistlib
import tempfile
import sys
import unittest
from pathlib import Path
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import build


class ElectronHelperTests(unittest.TestCase):
    def test_localized_display_name_preserves_helper_resolution(self):
        with tempfile.TemporaryDirectory() as directory:
            app = Path(directory) / 'AI Secretary.app'
            (app / 'Contents').mkdir(parents=True)
            info = {'CFBundleName': 'AI Secretary', 'CFBundleDisplayName': 'AI Секретарь'}
            plist = app / 'Contents/Info.plist'
            plist.write_bytes(plistlib.dumps(info))
            for suffix in ['', ' (Renderer)', ' (GPU)', ' (Plugin)']:
                name = f'AI Secretary Helper{suffix}'
                binary = app / 'Contents/Frameworks' / f'{name}.app' / 'Contents/MacOS' / name
                binary.parent.mkdir(parents=True)
                binary.touch()
                binary.chmod(0o755)
            build.validate_electron_helpers(app)
            info['CFBundleName'] = 'AI Секретарь'
            plist.write_bytes(plistlib.dumps(info))
            with self.assertRaisesRegex(ValueError, 'Electron helper does not match CFBundleName'):
                build.validate_electron_helpers(app)


class DetachImageTests(unittest.TestCase):
    @patch.object(build.time, 'sleep')
    @patch.object(build, 'run')
    def test_retries_busy_image(self, run, sleep):
        run.side_effect = [subprocess.CalledProcessError(16, 'hdiutil'), None]
        build.detach_image('/test/image')
        self.assertEqual(run.call_count, 2)
        sleep.assert_called_once_with(2)

    @patch.object(build.time, 'sleep')
    @patch.object(build, 'run')
    def test_stops_after_five_attempts(self, run, sleep):
        run.side_effect = subprocess.CalledProcessError(16, 'hdiutil')
        with self.assertRaises(subprocess.CalledProcessError):
            build.detach_image('/test/image')
        self.assertEqual(run.call_count, 5)
        self.assertEqual(sleep.call_count, 4)

    @patch.object(build.time, 'sleep')
    @patch.object(build, 'run')
    def test_other_error_is_not_retried(self, run, sleep):
        run.side_effect = subprocess.CalledProcessError(1, 'hdiutil')
        with self.assertRaises(subprocess.CalledProcessError):
            build.detach_image('/test/image')
        run.assert_called_once()
        sleep.assert_not_called()


class DevelopmentBuildTests(unittest.TestCase):
    def test_unique_identity_preserves_release_base_and_refuses_release_signing(self):
        self.assertEqual(build.local_build_identity('1.2.3'), '1.2.3')
        with patch.object(build.release, 'signed', return_value=False):
            self.assertRegex(build.local_build_identity('1.2.3', True), r'^1\.2\.3\+dev\.\d{14}$')
        with patch.object(build.release, 'signed', return_value=True):
            with self.assertRaisesRegex(ValueError, 'Development builds'):
                build.local_build_identity('1.2.3', True)

    def test_configuration_overrides_artifact_without_modifying_package(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(build, 'OUT', Path(directory)):
            package = (build.HERE / 'package.json').read_bytes()
            version = '1.2.3+dev.20261019090000'
            configuration = Path(build.electron_configuration(version, True))
            result = subprocess.check_output(['node', '-e',
                'const c=require(process.argv[1]);process.stdout.write(JSON.stringify({version:c.extraMetadata.version,plist:c.mac.extendInfo.CFBundleShortVersionString,hook:typeof c.afterPack}));', str(configuration)], text=True)
            self.assertEqual(json.loads(result), {'version': version, 'plist': version, 'hook': 'function'})
            self.assertEqual((build.HERE / 'package.json').read_bytes(), package)


class BundledComponentsTests(unittest.TestCase):
    def test_dmg_requires_all_builtin_plugins_and_skills_and_checks_hashes(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            packages = []
            names = {'jira': 'jira_resources', 'confluence': 'confluence_resources',
                     'mts_link': 'mts_link_meetings', 'gitlab': 'gitlab_resources',
                     'office': 'microsoft_office', 'plantuml': 'plantuml', 'mermaid': 'mermaid', 'drawio': 'drawio'}
            for name, plugin_id in names.items():
                file = root / (name + '.secretary-plugin')
                file.write_bytes(b'synthetic plugin')
                packages.append({'id': plugin_id, 'file': file.name, 'sha256': build.digest(file)})
            (root / 'plugins.json').write_text(json.dumps(packages))
            skill = root / 'mts-presentation.zip'
            skill.write_bytes(b'synthetic skill')
            skills = [{'id': 'mts-presentation', 'file': skill.name, 'sha256': build.digest(skill)}]
            mr_skill = root / 'merge-request-review.zip'
            mr_skill.write_bytes(b'synthetic MR skill')
            skills.append({'id': 'merge-request-review', 'file': mr_skill.name, 'sha256': build.digest(mr_skill)})
            for name in ('mts-arch-c4', 'mts-arch-adr', 'mts-arch-ops', 'skill-creator'):
                file = root / (name + '.zip')
                file.write_bytes(b'synthetic bundled skill')
                skills.append({'id': name, 'file': file.name, 'sha256': build.digest(file)})
            (root / 'skills.json').write_text(json.dumps(skills))
            build.verify_bundled_plugins(root)
            (root / 'plugins.json').write_text(json.dumps(packages[:-1]))
            with self.assertRaisesRegex(ValueError, 'Mermaid'):
                build.verify_bundled_plugins(root)
            (root / 'plugins.json').write_text(json.dumps(packages))
            for missing in range(len(skills)):
                (root / 'skills.json').write_text(json.dumps(skills[:missing] + skills[missing+1:]))
                with self.assertRaisesRegex(ValueError, 'ADR skills'):
                    build.verify_bundled_plugins(root)
            (root / 'skills.json').write_text(json.dumps(skills))
            skill.write_bytes(b'corrupt')
            with self.assertRaisesRegex(ValueError, 'checksum'):
                build.verify_bundled_plugins(root)

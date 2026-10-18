"""Run relocated Docker entry points from outside a checkout, without Docker."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]


@unittest.skipUnless(os.name == 'posix', 'POSIX Docker entry scripts')
class DockerEntryPoints(unittest.TestCase):
    def test_compose_and_build_use_repo_environment_from_another_directory(self):
        with tempfile.TemporaryDirectory(prefix='layout with spaces ') as temporary:
            base = Path(temporary).resolve()
            checkout = base / 'checkout'
            docker = checkout / 'platforms/docker'
            docker.mkdir(parents=True)
            (checkout / 'version').write_text('1.2.3\n')
            (checkout / '.env').write_text('SYNTHETIC_SETTING=preserved\n')
            (docker / 'compose.yaml').write_text('name: synthetic\n')
            for name in ['compose.sh', 'build-images.sh']:
                shutil.copy2(ROOT / 'platforms/docker' / name, docker / name)
            binaries = base / 'bin'
            binaries.mkdir()
            executable = binaries / 'docker'
            executable.write_text(f'#!{sys.executable}\nimport os,sys,json\nprint(json.dumps(dict(args=sys.argv[1:],cwd=os.getcwd(),version=os.environ.get("APP_VERSION"))))\n')
            executable.chmod(0o755)
            environment = {k: v for k, v in os.environ.items() if k != 'APP_VERSION'}
            environment['PATH'] = str(binaries) + os.pathsep + environment['PATH']
            for script, arguments, expected_tail in [
                ('compose.sh', ['-f', 'platforms/docker/compose.local-web.yaml', 'config'],
                 ['-f', 'platforms/docker/compose.local-web.yaml', 'config']),
                ('build-images.sh', [], ['build', 'api', 'document-parser', 'cert-init']),
            ]:
                with self.subTest(script=script):
                    result = subprocess.run(['sh', str(docker / script), *arguments], cwd=base,
                                            env=environment, check=True, capture_output=True, text=True)
                    actual = json.loads(result.stdout)
                    self.assertEqual(actual['cwd'], str(checkout))
                    self.assertEqual(actual['version'], '1.2.3')
                    self.assertEqual(actual['args'], ['compose', '--project-directory', str(checkout),
                                                     '-f', str(docker / 'compose.yaml'), *expected_tail])
            self.assertEqual((checkout / '.env').read_text(), 'SYNTHETIC_SETTING=preserved\n')

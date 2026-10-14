"""Exercise the real MSVC environment import on the Windows build host."""
import importlib.util
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest
from unittest.mock import patch


spec = importlib.util.spec_from_file_location(
    'pgvector_payload', Path(__file__).resolve().parents[1] / 'pgvector_payload.py')
pgvector = importlib.util.module_from_spec(spec)
spec.loader.exec_module(pgvector)


@unittest.skipUnless(os.name == 'nt', 'requires Windows and Visual Studio C++ tools')
class CompilerEnvironmentTests(unittest.TestCase):
    def test_imported_environment_compiles_c_source_with_standard_headers(self):
        # Exercise vcvars64.bat even when tests inherit a developer command prompt.
        with patch.dict(os.environ, {'VSCMD_ARG_TGT_ARCH': ''}):
            environment = pgvector.compiler_environment()
        self.assertEqual(environment.get('VSCMD_ARG_TGT_ARCH'), 'x64')
        compiler = shutil.which('cl', path=environment.get('PATH'))
        self.assertIsNotNone(compiler)
        self.assertIsNotNone(shutil.which('nmake', path=environment.get('PATH')))
        with tempfile.TemporaryDirectory(prefix='pgvector build ') as temporary:
            directory = Path(temporary)
            source = directory / 'sample.c'
            source.write_text('#include <stdio.h>\nint sample(void) { return EOF; }\n')
            result = subprocess.run(
                [compiler, '/nologo', '/c', str(source), '/Fo' + str(directory / 'sample.obj')],
                env=environment, cwd=directory, capture_output=True, text=True, timeout=60)
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertTrue((directory / 'sample.obj').is_file())

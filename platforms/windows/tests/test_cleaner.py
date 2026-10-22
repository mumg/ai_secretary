import importlib.util
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
ROOT=Path(__file__).resolve().parents[3]
spec=importlib.util.spec_from_file_location('cleaner_builder',ROOT/'platforms/windows/build-cleaner.py')
builder=importlib.util.module_from_spec(spec);spec.loader.exec_module(builder)
class CleanerBuildTests(unittest.TestCase):
 def test_commit_identity_and_native_target(self):
  with tempfile.TemporaryDirectory() as tmp:
   out=Path(tmp)
   def compile(command,**kwargs):
    self.assertEqual(command[-1],'./cmd/secretary-cleaner')
    self.assertIn('main.version=',command[command.index('-ldflags')+1])
    self.assertEqual(kwargs['env']['GOOS'],'windows')
    self.assertEqual(kwargs['env']['GOARCH'],'amd64')
    Path(command[command.index('-o')+1]).write_bytes(b'synthetic PE')
   with patch.object(builder,'OUT',out),patch.object(builder.subprocess,'run',side_effect=compile):
    artifact=builder.build('abcdef123456');builder.verify('abcdef123456')
    self.assertIn('abcdef123456',artifact.name)
    artifact.write_bytes(b'changed')
    with self.assertRaisesRegex(ValueError,'checksum'):builder.verify('abcdef123456')
 def test_bad_identifiers_cannot_inject_flags_or_paths(self):
  for value in ['../bad','bad/name','-X','bad value','bad\nvalue']:
   with self.subTest(value=value),self.assertRaises(ValueError):builder.identity(value)
if __name__=='__main__':unittest.main()

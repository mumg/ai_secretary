import json
from pathlib import Path
import sys
import tempfile
import unittest
import hashlib
import shutil

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import artifact


class ArtifactTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.directory = Path(self.temp.name)
        self.sha = 'a' * 40
        self.version = '1.2.3'
        self.installer = self.directory / 'AI-Secretary-Setup-1.2.3-windows-x64.exe'
        self.installer.write_bytes(b'built Windows installer')
        self.checksum = self.directory / 'SHA256SUMS'
        self.checksum.write_text(f'{hashlib.sha256(self.installer.read_bytes()).hexdigest()}  {self.installer.name}\n')
        self.manifest = self.directory / 'artifact.json'
        self.manifest.write_text(json.dumps(artifact.metadata(self.directory, self.version, self.sha)))

    def test_valid_promotion(self):
        artifact.verify(self.directory, self.version, self.sha)
        self.assertEqual(json.loads(self.manifest.read_text())['validation'], 'windows-build-verified')

    def paired(self):
        directories = self.directory / 'artifacts'
        for variant, suffix in artifact.VARIANTS.items():
            directory = directories / variant
            directory.mkdir(parents=True)
            name = f'AI-Secretary-Setup-{self.version}-windows-x64{suffix}.exe'
            (directory / name).write_bytes(variant.encode())
            digest = hashlib.sha256(variant.encode()).hexdigest()
            (directory / 'SHA256SUMS').write_text(f'{digest}  {name}\n')
            (directory / 'artifact.json').write_text(json.dumps(artifact.metadata(directory,self.version,self.sha,variant)))
        return directories

    def test_both_built_variants_publish_together_without_private_metadata(self):
        directories = self.paired()
        output = self.directory / 'public'
        artifact.prepare_public(directories,output,self.version,self.sha)
        self.assertEqual(len(list(output.glob('*.exe'))),2)
        self.assertEqual(len((output/'SHA256SUMS').read_text().splitlines()),2)
        self.assertFalse((output/'artifact.json').exists())
        with self.assertRaises(ValueError):
            artifact.prepare_public(directories,output,self.version,self.sha)

    def test_partial_pair_or_different_source_never_publishes(self):
        directories = self.paired()
        manifest = directories/'embeddinggemma-2/artifact.json'
        body=json.loads(manifest.read_text());body['commit']='b'*40;manifest.write_text(json.dumps(body))
        with self.assertRaises(ValueError):
            artifact.prepare_public(directories,self.directory/'public',self.version,self.sha)
        self.assertFalse((self.directory/'public').exists())
        shutil.rmtree(directories/'embeddinggemma-2')
        with self.assertRaises(ValueError):
            artifact.prepare_public(directories,self.directory/'public',self.version,self.sha)

    def test_other_commit_or_version_rejected(self):
        for version, sha in [('1.2.4', self.sha), (self.version, 'b' * 40)]:
            with self.assertRaises(ValueError):
                artifact.verify(self.directory, version, sha)

    def test_tampered_installer_and_checksums_rejected(self):
        self.installer.write_bytes(b'changed')
        with self.assertRaises(ValueError):
            artifact.verify(self.directory, self.version, self.sha)
        self.checksum.write_text(f'{hashlib.sha256(self.installer.read_bytes()).hexdigest()}  {self.installer.name}\n')
        with self.assertRaises(ValueError):
            artifact.verify(self.directory, self.version, self.sha)

    def test_extra_installer_and_unverified_metadata_rejected(self):
        extra = self.directory / 'unexpected.exe'
        extra.touch()
        with self.assertRaises(ValueError):
            artifact.verify(self.directory, self.version, self.sha)
        extra.unlink()
        data = json.loads(self.manifest.read_text())
        data['validation'] = 'not-tested'
        self.manifest.write_text(json.dumps(data))
        with self.assertRaises(ValueError):
            artifact.verify(self.directory, self.version, self.sha)

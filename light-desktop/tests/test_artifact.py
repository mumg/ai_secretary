import sys
from pathlib import Path
import tempfile
import unittest


sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import artifact


class RemoteArtifactTest(unittest.TestCase):
    def test_windows_provenance_detects_changes(self):
        with tempfile.TemporaryDirectory() as temporary:
            directory = Path(temporary)
            path = directory / "AI-Secretary-Remote-1.2.3-win-x64.exe"
            path.write_bytes(b"MZexample")
            artifact.create(directory, "win", "1.2.3", "a" * 40)
            artifact.verify(directory, "win", "1.2.3", "a" * 40)
            path.write_bytes(b"MZchanged")
            with self.assertRaisesRegex(ValueError, "checksum mismatch"):
                artifact.verify(directory, "win", "1.2.3", "a" * 40)

    def test_mac_requires_exact_versioned_image(self):
        with tempfile.TemporaryDirectory() as temporary:
            directory = Path(temporary)
            (directory / "AI-Secretary-Remote-1.2.2-mac-universal.dmg").write_bytes(b"image")
            with self.assertRaisesRegex(ValueError, "expected Remote installer"):
                artifact.create(directory, "mac", "1.2.3", "b" * 40)


if __name__ == "__main__":
    unittest.main()

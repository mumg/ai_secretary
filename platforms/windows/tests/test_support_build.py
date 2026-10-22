import hashlib
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch


SCRIPT = Path(__file__).resolve().parents[1] / "build-support.py"
SPEC = importlib.util.spec_from_file_location("support_build", SCRIPT)
BUILD = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(BUILD)


class SupportArtifactTests(unittest.TestCase):
    def setUp(self):
        self.directory = tempfile.TemporaryDirectory()
        self.addCleanup(self.directory.cleanup)
        self.root = Path(self.directory.name)
        (self.root / "version").write_text("1.2.3\n")
        self.out = self.root / "support"
        self.out.mkdir()
        self.build_id = "a" * 12
        self.commit = "a" * 40
        names = [
            f"AI-Secretary-Support-1.2.3-{self.build_id}-windows-x64.exe",
            f"AI-Secretary-Diagnose-1.2.3-{self.build_id}-windows-x64.exe",
            "ai-secretary-support-relay-linux-amd64",
            "ai-secretary-diagnose-macos-arm64",
            "ai-secretary-diagnose-linux-amd64",
            "AI-Secretary-Support-Licenses.zip",
        ]
        self.artifact = {"protocol": 1, "version": f"1.2.3+support.{self.build_id}",
                         "source_commit": self.commit, "files": {}}
        for name in names:
            data = ("synthetic artifact " + name).encode()
            (self.out / name).write_bytes(data)
            self.artifact["files"][name] = hashlib.sha256(data).hexdigest()
        self.write_manifest()
        for mock in (patch.object(BUILD, "ROOT", self.root), patch.object(BUILD, "OUT", self.out),
                     patch.object(BUILD, "PUBLIC_OUT", self.root / "public"),
                     patch.object(BUILD.subprocess, "check_output", return_value=self.commit + "\n")):
            mock.start()
            self.addCleanup(mock.stop)

    def write_manifest(self):
        (self.out / "artifact.json").write_text(json.dumps(self.artifact))
        (self.out / "SHA256SUMS").write_text("".join(
            f"{value}  {name}\n" for name, value in self.artifact["files"].items()))

    def test_verified_source_and_complete_artifacts(self):
        BUILD.verify(self.build_id)

    def test_wrong_source_or_version_is_rejected(self):
        for field, bad in (("source_commit", "b" * 40), ("version", "1.2.3+support.other"), ("protocol", 2)):
            with self.subTest(field=field):
                original = self.artifact[field]
                self.artifact[field] = bad
                self.write_manifest()
                with self.assertRaisesRegex(ValueError, "source or version mismatch"):
                    BUILD.verify(self.build_id)
                self.artifact[field] = original

    def test_missing_asset_is_rejected_even_with_consistent_manifest(self):
        del self.artifact["files"]["AI-Secretary-Support-Licenses.zip"]
        self.write_manifest()
        with self.assertRaisesRegex(ValueError, "file set mismatch"):
            BUILD.verify(self.build_id)

    def test_modified_binary_is_rejected(self):
        (self.out / "ai-secretary-diagnose-linux-amd64").write_bytes(b"modified")
        with self.assertRaisesRegex(ValueError, "artifact mismatch"):
            BUILD.verify(self.build_id)

    def test_checksum_manifest_change_is_rejected(self):
        (self.out / "SHA256SUMS").write_text("")
        with self.assertRaisesRegex(ValueError, "Checksum manifest mismatch"):
            BUILD.verify(self.build_id)

    def test_public_bundle_has_no_private_binaries_metadata_or_hashes(self):
        BUILD.prepare_public(self.build_id)
        client = f"AI-Secretary-Support-1.2.3-{self.build_id}-windows-x64.exe"
        self.assertEqual({p.name for p in BUILD.PUBLIC_OUT.iterdir()},
                         {client, "AI-Secretary-Support-Licenses.zip", "SHA256SUMS"})
        checksums = (BUILD.PUBLIC_OUT / "SHA256SUMS").read_text()
        self.assertEqual(len(checksums.splitlines()), 2)
        for name, digest in self.artifact["files"].items():
            if name not in (client, "AI-Secretary-Support-Licenses.zip"):
                self.assertNotIn(name, checksums)
                self.assertNotIn(digest, checksums)
        for name in (client, "AI-Secretary-Support-Licenses.zip"):
            self.assertEqual((BUILD.PUBLIC_OUT / name).read_bytes(), (self.out / name).read_bytes())

    def test_public_bundle_rejects_directory_containing_other_files(self):
        BUILD.PUBLIC_OUT.mkdir()
        (BUILD.PUBLIC_OUT / "private.exe").write_bytes(b"synthetic private binary")
        with self.assertRaisesRegex(ValueError, "must be empty"):
            BUILD.prepare_public(self.build_id)

    def test_public_bundle_requires_explicit_source_identity(self):
        with self.assertRaisesRegex(ValueError, "identifier required"):
            BUILD.prepare_public(None)


if __name__ == "__main__":
    unittest.main()

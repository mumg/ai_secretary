import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / "scripts" / "publish_github_release.sh"


class PublishReleaseTests(unittest.TestCase):
    def run_publish(self, directory: Path, body: str | None, asset_name: str = "sample.dmg",
                    tag: str = "macos-v0.7.83", tag_commit: str | None = None) -> subprocess.CompletedProcess[str]:
        gh = directory / "gh"
        gh.write_text(
            "#!/usr/bin/env python3\n"
            "import json, os, pathlib, sys\n"
            "args = sys.argv[1:]\n"
            "pathlib.Path(os.environ['CALLS']).open('a').write(json.dumps(args) + '\\n')\n"
            "if args[:2] == ['release', 'view']:\n"
            "    if os.environ.get('MOCK_BODY') == '__missing__': sys.exit(1)\n"
            "    print(os.environ['MOCK_BODY'])\n"
            "if args[0] == 'api':\n"
            "    if args[1:3] == ['--method', 'POST']:\n"
            "        sha = next(value.removeprefix('sha=') for value in args if value.startswith('sha='))\n"
            "        print('commit\\t' + sha)\n"
            "    elif os.environ['MOCK_TAG']:\n"
            "        print('commit\\t' + os.environ['MOCK_TAG'])\n"
        )
        gh.chmod(0o755)
        asset = directory / asset_name
        asset.write_bytes(b"release asset")
        env = os.environ.copy()
        env.update(
            PATH=f"{directory}:{env['PATH']}",
            CALLS=str(directory / "calls.jsonl"),
            MOCK_BODY="__missing__" if body is None else body,
            MOCK_TAG=tag_commit if tag_commit is not None else ("a" * 40 if body is not None else ""),
            GITHUB_ACTIONS="true",
            GITHUB_REPOSITORY="mumg/ai_secretary",
            GH_TOKEN="test-token",
            GITHUB_SHA="a" * 40,
        )
        return subprocess.run(
            ["bash", str(SCRIPT), tag, "macOS 0.7.83", "Описание", str(asset)],
            env=env,
            text=True,
            capture_output=True,
            check=False,
        )

    def test_new_release_targets_source_repository_and_tags_artifact_commit(self):
        with tempfile.TemporaryDirectory() as name:
            directory = Path(name)
            result = self.run_publish(directory, None)
            self.assertEqual(result.returncode, 0, result.stderr)
            calls = [json.loads(line) for line in (directory / "calls.jsonl").read_text().splitlines()]
            self.assertEqual(len(calls), 4)
            tag_ref, create = calls[-2:]
            self.assertEqual(tag_ref[:4], ["api", "--method", "POST", "repos/mumg/ai_secretary/git/refs"])
            self.assertIn("ref=refs/tags/macos-v0.7.83", tag_ref)
            self.assertIn("sha=" + "a" * 40, tag_ref)
            self.assertEqual(create[:3], ["release", "create", "macos-v0.7.83"])
            self.assertEqual(create[create.index("--repo") + 1], "mumg/ai_secretary")
            self.assertIn("--verify-tag", create)
            self.assertIn("Source commit: " + "a" * 40, create[create.index("--notes") + 1])

    def test_existing_release_is_reused_only_for_same_source_commit(self):
        with tempfile.TemporaryDirectory() as name:
            directory = Path(name)
            other = self.run_publish(directory, "Описание\n\nSource commit: " + "b" * 40)
            self.assertNotEqual(other.returncode, 0)
            self.assertIn("another source commit", other.stderr)
            calls = [json.loads(line) for line in (directory / "calls.jsonl").read_text().splitlines()]
            self.assertTrue(all(call[:2] == ["release", "view"] for call in calls))
            same = self.run_publish(directory, "Описание\n\nSource commit: " + "a" * 40)
            self.assertEqual(same.returncode, 0, same.stderr)

    def test_existing_tag_for_another_commit_cannot_be_used_for_a_release(self):
        with tempfile.TemporaryDirectory() as name:
            directory = Path(name)
            result = self.run_publish(directory, None, tag_commit="b" * 40)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn("does not point to the source commit", result.stderr)
            calls = [json.loads(line) for line in (directory / "calls.jsonl").read_text().splitlines()]
            self.assertEqual(len(calls), 2)
            self.assertEqual(calls[-1][:2], ["api", "repos/mumg/ai_secretary/git/matching-refs/tags/macos-v0.7.83"])

    def test_support_notes_contain_only_supplied_description(self):
        with tempfile.TemporaryDirectory() as name:
            directory = Path(name)
            result = self.run_publish(directory, None, tag="windows-support-v1.2.3-" + "a" * 12)
            self.assertEqual(result.returncode, 0, result.stderr)
            create = json.loads((directory / "calls.jsonl").read_text().splitlines()[-1])
            self.assertEqual(create[create.index("--notes") + 1], "Описание")

    def test_support_without_footer_is_reused_only_when_tag_binds_source(self):
        with tempfile.TemporaryDirectory() as name:
            directory = Path(name)
            same = self.run_publish(directory, "Описание", tag="windows-support-v1.2.3-" + "a" * 12)
            self.assertEqual(same.returncode, 0, same.stderr)
            other = self.run_publish(directory, "Описание", tag="windows-support-v1.2.3-" + "b" * 12)
            self.assertNotEqual(other.returncode, 0)
            self.assertIn("another source commit", other.stderr)

    def test_linux_packages_are_accepted_for_release(self):
        for extension in ("AppImage", "deb", "rpm"):
            with self.subTest(extension=extension), tempfile.TemporaryDirectory() as name:
                result = self.run_publish(Path(name), None, f"sample.{extension}")
                self.assertEqual(result.returncode, 0, result.stderr)

    def test_unexpected_asset_is_rejected(self):
        for asset in ("source.tar.gz", "source.zip", "artifact.json", "arbitrary-linux-binary"):
            with self.subTest(asset=asset), tempfile.TemporaryDirectory() as name:
                result = self.run_publish(Path(name), None, asset)
                self.assertNotEqual(result.returncode, 0)
                self.assertIn("unsupported release asset", result.stderr)

    def test_only_public_support_client_and_licenses_are_accepted(self):
        for asset in ("AI-Secretary-Support-Licenses.zip", "AI-Secretary-Support-1.2.3-test-windows-x64.exe"):
            with self.subTest(asset=asset), tempfile.TemporaryDirectory() as name:
                result = self.run_publish(Path(name), None, asset)
                self.assertEqual(result.returncode, 0, result.stderr)

    def test_private_support_tools_are_rejected_including_exe(self):
        for asset in ("AI-Secretary-Diagnose-1.2.3-test-windows-x64.exe",
                      "ai-secretary-diagnose-linux-amd64", "ai-secretary-diagnose-macos-arm64",
                      "ai-secretary-support-relay-linux-amd64"):
            with self.subTest(asset=asset), tempfile.TemporaryDirectory() as name:
                result = self.run_publish(Path(name), None, asset)
                self.assertNotEqual(result.returncode, 0)
                self.assertIn("Private support operator asset refused", result.stderr)


if __name__ == "__main__":
    unittest.main()

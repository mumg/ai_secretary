"""Release promotion uses only fictional changelog entries and temporary files."""

import datetime as dt
import importlib.util
from pathlib import Path
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location("promote_backlog", ROOT / "scripts/promote_backlog.py")
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)


def fixture(root: Path, backlog: str) -> None:
    files = {
        "version": "1.2.3\n",
        "CHANGELOG.md": "# Changes\n\n## [Не выпущено]\n\n" + backlog +
                        "\n\n## [1.2.3] - 2026-10-01\n\n- Earlier neutral change.\n",
        "backend/pyproject.toml": 'version = "1.2.3"\n',
        "platforms/windows/installer.iss": '#define AppVersion "1.2.3"\n',
        "platforms/macos/package.json": '{"version": "1.2.3"}\n',
        "platforms/macos/package-lock.json": '{"version": "1.2.3", "packages": {"": {"version": "1.2.3"}}}\n',
        "platforms/light-desktop/package.json": '{"version": "1.2.3"}\n',
        "platforms/light-desktop/package-lock.json": '{"version": "1.2.3", "packages": {"": {"version": "1.2.3"}}}\n',
        "backend/internal/server/llm_fix_manifest.json": '{"release_version": "1.2.3", "fixes": []}\n',
        "platforms/web/public/assets/changelog.md": "Previous bundle\n",
    }
    for name, content in files.items():
        path = root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")


class PromoteBacklogTests(unittest.TestCase):
    def test_promotes_all_entries_into_one_version_section(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            fixture(root, "### Added · web\n\n- Neutral feature.\n\n### Fixed · macOS\n\n- Neutral fix.")
            result = MODULE.promote(root, dt.date(2026, 10, 6))
            self.assertEqual(result, "1.2.4")
            changelog = (root / "CHANGELOG.md").read_text()
            self.assertEqual(changelog.count("## [1.2.4] - 2026-10-06"), 1)
            self.assertIn("- Neutral feature.", changelog)
            self.assertIn("- Neutral fix.", changelog)
            self.assertNotIn("## [Не выпущено]", changelog)
            self.assertIn("## [1.2.4] - 2026-10-06", changelog)
            self.assertEqual((root / "platforms/web/public/assets/changelog.md").read_text(), changelog)
            self.assertEqual((root / "version").read_text(), "1.2.4\n")
            for name in ("platforms/macos/package-lock.json", "platforms/light-desktop/package-lock.json"):
                self.assertEqual((root / name).read_text().count('"version": "1.2.4"'), 2)
            self.assertIsNone(MODULE.promote(root, dt.date(2026, 10, 6)))

    def test_minor_directive_and_missing_metadata(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            fixture(root, "<!-- release: minor -->\n\n- Neutral contract update.")
            (root / "platforms/windows/installer.iss").write_text("invalid", encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "platforms/windows/installer.iss"):
                MODULE.promote(root, dt.date(2026, 10, 6))
            self.assertEqual((root / "version").read_text(), "1.2.3\n")
            (root / "platforms/windows/installer.iss").write_text('#define AppVersion "1.2.3"\n', encoding="utf-8")
            self.assertEqual(MODULE.promote(root, dt.date(2026, 10, 6)), "1.3.0")
            self.assertNotIn("<!-- release:", (root / "CHANGELOG.md").read_text())

    def test_explicit_version_skips_already_used_local_versions(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            fixture(root, "<!-- release-version: 1.2.7 -->\n\n- Neutral update.")
            self.assertEqual(MODULE.promote(root, dt.date(2026, 10, 10)), "1.2.7")
            self.assertNotIn("release-version:", (root / "CHANGELOG.md").read_text())
            self.assertEqual((root / "version").read_text(), "1.2.7\n")

    def test_explicit_version_rejects_reuse_and_conflicts(self):
        for directive in ("1.2.3", "1.2.2", "invalid"):
            with self.subTest(directive=directive), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                fixture(root, f"<!-- release-version: {directive} -->\n\n- Neutral update.")
                with self.assertRaises(ValueError):
                    MODULE.promote(root, dt.date(2026, 10, 10))
                self.assertEqual((root / "version").read_text(), "1.2.3\n")
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            fixture(root, "<!-- release-version: 1.2.7 -->\n<!-- release: minor -->\n- Neutral update.")
            with self.assertRaises(ValueError):
                MODULE.promote(root, dt.date(2026, 10, 10))

    def test_empty_backlog_does_not_reuse_a_released_version(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            fixture(root, "")
            self.assertIsNone(MODULE.promote(root, dt.date(2026, 10, 6)))
            self.assertEqual((root / "version").read_text(), "1.2.3\n")

    def test_finalizes_an_already_versioned_release_without_bumping_again(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            fixture(root, "")
            self.assertEqual(MODULE.promote(root, dt.date(2026, 10, 11), finalize_existing=True), "1.2.3")
            changelog = (root / "CHANGELOG.md").read_text()
            self.assertNotIn("## [Не выпущено]", changelog)
            self.assertEqual((root / "platforms/web/public/assets/changelog.md").read_text(), changelog)
            self.assertEqual((root / "version").read_text(), "1.2.3\n")
            self.assertIsNone(MODULE.promote(root, dt.date(2026, 10, 11), finalize_existing=True))


if __name__ == "__main__":
    unittest.main()

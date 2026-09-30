import importlib.util
from pathlib import Path
import tempfile
import unittest


SCRIPT = Path(__file__).resolve().parents[1] / "scripts" / "reset_macos_local.py"
spec = importlib.util.spec_from_file_location("reset_macos_local", SCRIPT)
reset = importlib.util.module_from_spec(spec)
spec.loader.exec_module(reset)


class ResetMacOSLocalTest(unittest.TestCase):
    def test_removes_only_application_data(self):
        with tempfile.TemporaryDirectory() as directory:
            home = Path(directory)
            for path in reset.data_paths(home):
                path.mkdir(parents=True)
                (path / "test.db").write_text("test")
            other = home / "Library" / "Application Support" / "Other App"
            other.mkdir()
            (other / "data").write_text("keep")
            reset.remove_data(home)
            self.assertTrue(all(not path.exists() for path in reset.data_paths(home)))
            self.assertEqual((other / "data").read_text(), "keep")

    def test_refuses_symlink_before_removing_any_data(self):
        with tempfile.TemporaryDirectory() as directory:
            home = Path(directory)
            paths = reset.data_paths(home)
            paths[0].mkdir(parents=True)
            target = home / "outside"
            target.mkdir()
            paths[1].symlink_to(target, target_is_directory=True)
            with self.assertRaisesRegex(RuntimeError, "symlink"):
                reset.remove_data(home)
            self.assertTrue(paths[0].exists())
            self.assertTrue(target.exists())


if __name__ == "__main__":
    unittest.main()

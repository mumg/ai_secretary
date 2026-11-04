import importlib.util
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest
from unittest.mock import patch

ROOT=Path(__file__).resolve().parents[3]
spec=importlib.util.spec_from_file_location('remote_bundle_build',ROOT/'platforms/light-desktop/build.py')
build=importlib.util.module_from_spec(spec);spec.loader.exec_module(build)

class RemoteBundleTests(unittest.TestCase):
    def test_shared_resources_are_staged_byte_for_byte(self):
        with tempfile.TemporaryDirectory() as directory:
            root=Path(directory);source=root/'platforms/macos';target=root/'platforms/light-desktop'
            (source/'assets').mkdir(parents=True);target.mkdir(parents=True)
            (source/'desktop-notifications.cjs').write_bytes(b'synthetic module')
            (source/'assets/notification-icon.png').write_bytes(b'synthetic icon')
            with patch.object(build,'ROOT',root),patch.object(build,'HERE',target):build.stage_shared_resources()
            self.assertEqual((target/'desktop-notifications.cjs').read_bytes(),b'synthetic module')
            self.assertEqual((target/'notification-icon.png').read_bytes(),b'synthetic icon')

    def test_real_asar_requires_current_notification_resources_and_dependencies(self):
        libraries=[ROOT/'platforms/light-desktop/node_modules',ROOT/'platforms/macos/node_modules']
        library=next((p for p in libraries if (p/'@electron/asar').is_dir()),None)
        self.assertIsNotNone(library,'Install the locked Electron build dependencies before running bundle tests')
        env={**os.environ,'NODE_PATH':str(library)}
        with tempfile.TemporaryDirectory() as directory:
            root=Path(directory);source=root/'platforms/macos';(source/'assets').mkdir(parents=True)
            (source/'desktop-notifications.cjs').write_bytes(b'synthetic current module')
            (source/'assets/notification-icon.png').write_bytes(b'synthetic icon')
            resources=root/'resources';resources.mkdir();out=root/'packed';out.mkdir()
            names=['main.cjs','preload.cjs','desktop-notifications.cjs','notification-icon.png',
                   'node_modules/ws/index.js','node_modules/pngjs/lib/png.js']
            for name in names:
                file=resources/name;file.parent.mkdir(parents=True,exist_ok=True);file.write_bytes(b'synthetic file')
            shutil.copyfile(source/'desktop-notifications.cjs',resources/'desktop-notifications.cjs')
            shutil.copyfile(source/'assets/notification-icon.png',resources/'notification-icon.png')
            def pack():
                subprocess.run(['node','-e',"require('@electron/asar').createPackage(process.argv[1],process.argv[2]).catch(e=>{console.error(e);process.exit(1)});",str(resources),str(out/'app.asar')],env=env,check=True,capture_output=True)
            with patch.object(build,'ROOT',root),patch.object(build,'HERE',resources),patch.dict(os.environ,{'NODE_PATH':str(library)}):
                pack();build.verify_packaged_resources(out)
                (resources/'desktop-notifications.cjs').write_bytes(b'stale module');pack()
                with self.assertRaisesRegex(ValueError,'stale'):build.verify_packaged_resources(out)
                (resources/'desktop-notifications.cjs').unlink();pack()
                with self.assertRaisesRegex(ValueError,'missing'):build.verify_packaged_resources(out)
            with self.assertRaisesRegex(ValueError,'missing'):build.verify_packaged_resources(root/'empty')

if __name__=='__main__':unittest.main()

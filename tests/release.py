"""Exercise future releases without touching this checkout or any live account."""
import json
from pathlib import Path
import plistlib
import shutil
import subprocess
import sys
import tempfile
import unittest
import zipfile

ROOT = Path(__file__).resolve().parents[1]


class ReleaseTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        for name in ("internal/bridge/release.json", "tools/release.py", "Mac/Info.plist"):
            target = self.root / name
            target.parent.mkdir(parents=True)
            shutil.copyfile(ROOT / name, target)
        shutil.copytree(ROOT / "Extension", self.root / "Extension")
        self.manifest = self.root / "Extension/manifest.json"
        self.record = self.root / "internal/bridge/release.json"
        self.info = self.root / "Mac/Info.plist"
        self.old = json.loads(self.record.read_bytes())
        self.version = self.old["version"]

    def release(self, *args, fails=False):
        p = subprocess.run([sys.executable, "-B", "tools/release.py", *args],
                           cwd=self.root, capture_output=True, text=True)
        self.assertEqual(p.returncode, 1 if fails else 0, p.stderr or p.stdout)
        if fails:
            self.assertIn("Release check failed", p.stderr)
        return p.stdout.strip()

    def test_bump_keeps_both_packages_in_sync(self):
        major, minor, patch = map(int, self.version.split("."))
        new = f"{major}.{minor}.{patch + 1}" if patch < 65535 else f"{major}.{minor+1}.0"
        prev = json.loads(self.manifest.read_bytes())
        self.release("bump", new)
        self.assertEqual(self.release("version"), new)
        record = json.loads(self.record.read_bytes())
        self.assertEqual(record["previousBridges"], [self.version] + self.old["previousBridges"])
        self.assertEqual(record["build"], self.old["build"] + 1)
        info = plistlib.loads(self.info.read_bytes())
        self.assertEqual(info["CFBundleShortVersionString"], new)
        self.assertEqual(info["CFBundleVersion"], str(record["build"]))
        self.release("extension", "out")
        prefix = f"Circle-Bridge-{new}"
        package = self.root / "out" / (prefix + ".zip")
        self.release("check", "--archive", package)
        with zipfile.ZipFile(package) as z:
            self.assertEqual(json.loads(z.read(prefix + "/manifest.json")), dict(prev, version=new))
        with zipfile.ZipFile(package, "a") as z:
            z.writestr(prefix + "/stale.js", b"")
        self.release("check", "--archive", package, fails=True)

    def test_reject_invalid_or_older_release_without_edits(self):
        files = [self.info, self.manifest, self.record]
        original = [p.read_bytes() for p in files]
        for value in (self.version, "0.24.0", "9.01.1", "65536.0.0", "1.2.3.4", "9.1", "9.1.1-dev"):
            self.release("bump", value, fails=True)
            self.assertEqual([p.read_bytes() for p in files], original)

    def test_mismatches_block_distribution(self):
        for path, broken in [
            (self.manifest, json.dumps(dict(json.loads(self.manifest.read_bytes()), version="0.24.0")).encode()),
            (self.info, plistlib.dumps(dict(plistlib.loads(self.info.read_bytes()), CFBundleVersion="0"))),
        ]:
            original = path.read_bytes()
            path.write_bytes(broken)
            self.release("check", fails=True)
            self.release("extension", "out", fails=True)
            self.assertFalse((self.root / "out").exists())
            path.write_bytes(original)

    def test_detect_stale_bundled_extension_and_helpers(self):
        bundle = self.root / "Circle.app"
        contents = bundle / "Contents"
        helpers = contents / "Helpers"
        helpers.mkdir(parents=True)
        for helper in ("circle", "relay"):
            (helpers / helper).write_bytes(b"fixture" + self.record.read_bytes())
        destination = contents / "Resources/Extension"
        shutil.copytree(self.manifest.parent, destination)
        shutil.copyfile(self.info, contents / "Info.plist")
        self.release("check", "--app", bundle)
        (destination / "worker.js").write_bytes(b"old")
        self.release("check", "--app", bundle, fails=True)
        shutil.copyfile(self.manifest.parent / "worker.js", destination / "worker.js")
        (helpers / "relay").write_bytes(b"stale relay")
        self.release("check", "--app", bundle, fails=True)


if __name__ == "__main__":
    unittest.main()

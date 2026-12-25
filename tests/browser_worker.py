"""Install a browser worker using a throwaway workspace and fake executable."""
import hashlib
import hmac
import json
from pathlib import Path
import stat
import subprocess
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from tools.browser_worker import issue
from deploy.browser.install import install, ORIGIN


class WorkerTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.home = self.root / "Tester's home"
        self.src = self.root / 'bundle'
        self.desktop = self.root / 'desktop.json'
        self.grant = self.root / 'grant.json'
        self.token = 'b' * 64
        self.desktop.write_text(json.dumps(dict(URL='https://owner.example', Token=self.token)))
        self.desktop.chmod(0o600)
        (self.src / 'Bridge').mkdir(parents=True)
        (self.src / 'relay').write_text('#!/bin/sh\ntest -r "$CIRCLE_HOME/workspace.json" && echo "$1"\n')

    def test_scoped(self):
        issue(self.desktop, self.grant)
        with self.assertRaises(FileExistsError):
            issue(self.desktop, self.grant)
        with self.assertRaises(ValueError):
            issue(self.grant, self.root / 'nested')
        path = install(self.src, self.grant, self.home, 'chromium')
        private = path.parent / 'workspace.json'
        self.assertEqual(stat.S_IMODE(private.stat().st_mode), 0o600)
        self.assertEqual(stat.S_IMODE(path.parent.stat().st_mode), 0o700)
        self.assertNotIn(self.token, private.read_text())
        self.assertEqual(json.loads(private.read_bytes()),
                         dict(BrowserOnly=True, URL='https://owner.example',
                              Token=hmac.new(self.token.encode(), b'Circle/independent-browser/v1', hashlib.sha256).hexdigest()))
        host = self.home / '.config/chromium/NativeMessagingHosts/com.circle.bridge.json'
        cfg = json.loads(host.read_bytes())
        self.assertEqual(cfg['allowed_origins'], [ORIGIN])
        self.assertEqual(subprocess.check_output([cfg['path'], ORIGIN], text=True).strip(), ORIGIN)
        with self.assertRaises(FileExistsError):
            install(self.src, self.grant, self.home, 'chromium')

    def test_private_grant_only(self):
        with self.assertRaises(ValueError):
            install(self.src, self.desktop, self.home, 'google-chrome')
        self.desktop.chmod(0o644)
        with self.assertRaises(ValueError):
            issue(self.desktop, self.grant)
        self.desktop.chmod(0o600)
        issue(self.desktop, self.grant)
        self.grant.chmod(0o644)
        with self.assertRaises(ValueError):
            install(self.src, self.grant, self.home, 'google-chrome')
        self.grant.unlink()
        self.grant.symlink_to(self.desktop)
        with self.assertRaises(ValueError):
            install(self.src, self.grant, self.home, 'google-chrome')


if __name__ == '__main__':
    unittest.main()

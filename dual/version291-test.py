from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[1]

class ReleaseConsistency(unittest.TestCase):
    def test_components(self):
        for path in ['dual/basalt.cjs', 'dual/package.py', 'dual/packaged-test.cjs', 'omarchy/README.txt', 'omarchy/desktop/src/shared/constants/strata-version.ts', 'unraid/source/gateway/main.go', 'windows/README.txt', 'windows/desktop/src/shared/constants/strata-version.ts', 'windows/prelogin/basalt.go']:
            with self.subTest(path=path):
                self.assertIn('2.9.1', (ROOT / path).read_text())

    def test_workflows(self):
        workflows = ROOT / '.github' / 'workflows'
        for name in ('desktop', 'gateway', 'publish-desktop'):
            text = (workflows / (name + '291.yml')).read_text()
            self.assertIn('2.9.1', text)
            if name == 'gateway':
                self.assertIn("BASE: '2.9.0'", text)
            else:
                self.assertIn('pair-desktop-291', text)
                self.assertNotIn('pair-desktop-290', text)

if __name__ == '__main__':
    unittest.main()

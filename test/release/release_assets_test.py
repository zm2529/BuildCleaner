from pathlib import Path
import json
import unittest

ROOT = Path(__file__).resolve().parents[2]

class ReleaseAssetsTest(unittest.TestCase):
    def test_npm_package_exists_and_has_expected_shape(self):
        pkg_path = ROOT / 'packaging' / 'npm' / 'package.json'
        self.assertTrue(pkg_path.exists(), 'packaging/npm/package.json missing')
        data = json.loads(pkg_path.read_text())
        self.assertEqual(data['name'], 'buildcleaner')
        self.assertEqual(data['bin'].get('buildcleaner'), 'bin/buildcleaner.js')
        self.assertIn('files', data)

    def test_bin_wrapper_and_installer_exist(self):
        self.assertTrue((ROOT / 'packaging' / 'npm' / 'bin' / 'buildcleaner.js').exists())
        self.assertTrue((ROOT / 'packaging' / 'npm' / 'lib' / 'install.js').exists())

    def test_homebrew_formula_template_mentions_download_url_and_sha(self):
        formula = (ROOT / 'packaging' / 'homebrew' / 'buildcleaner.rb').read_text()
        self.assertIn('class Codeclean < Formula', formula)
        self.assertIn('sha256', formula)
        self.assertIn('url ', formula)
        self.assertIn('bin.install', formula)

    def test_release_docs_cover_npm_and_brew(self):
        doc = (ROOT / 'docs' / 'release.md').read_text().lower()
        self.assertIn('npm', doc)
        self.assertIn('homebrew', doc)
        self.assertIn('checksums', doc)

    def test_release_manifest_script_exists(self):
        script = ROOT / 'scripts' / 'prepare_release.py'
        self.assertTrue(script.exists())
        content = script.read_text()
        self.assertIn('checksums.txt', content)
        self.assertIn('buildcleaner.rb', content)

if __name__ == '__main__':
    unittest.main()

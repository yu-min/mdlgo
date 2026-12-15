"""Development tests: deliberately reject changed inventory/license/vendor hashes and absent scanner."""
import contextlib, copy, io, pathlib, tempfile, unittest
from unittest.mock import patch
import compliance as c

class PolicyTests(unittest.TestCase):
    def test_unapproved_module(self):
        with patch.object(c,'inventory',return_value={'unknown/module':'v1.0.0'}):
            with self.assertRaisesRegex(ValueError,'unapproved module'): c.check()
    def test_unapproved_license(self):
        policy=copy.deepcopy(c.POLICY)
        policy['approved_modules']['golang.org/x/crypto']['license']='GPL-3.0-only'
        with patch.object(c,'POLICY',policy),patch.object(c,'inventory',side_effect=c.expected_modules):
            with self.assertRaisesRegex(ValueError,'unapproved license'): c.check()
    def test_modified_vendor_bytes(self):
        policy=copy.deepcopy(c.POLICY)
        files=policy['approved_modules']['golang.org/x/crypto']['files'];files[next(iter(files))]='0'*64
        with patch.object(c,'POLICY',policy),patch.object(c,'inventory',side_effect=c.expected_modules):
            with self.assertRaisesRegex(ValueError,'hash mismatch'): c.check()
    def test_binary_metadata_exact_target_and_module_set(self):
        info='binary: go1.27.5\n\tdep\tgolang.org/x/crypto\tv0.61.0\n\tdep\tgolang.org/x/sys\tv0.51.0\n\tbuild\tGOOS=linux\n\tbuild\tGOARCH=amd64\n'
        expected={'golang.org/x/crypto':'v0.61.0','golang.org/x/sys':'v0.51.0'}
        self.assertTrue(c.binary_metadata_matches(info,'1.27.5','linux','amd64',expected))
        self.assertFalse(c.binary_metadata_matches(info,'1.27.5','linux','arm64',expected))
        self.assertFalse(c.binary_metadata_matches(info,'1.27.5','linux','amd64',{'golang.org/x/crypto':'v0.61.0'}))
        self.assertFalse(c.binary_metadata_matches(info+'\t=>\tlocal\n','1.27.5','linux','amd64',expected))
    def test_target_specific_module_policy(self):
        policy=copy.deepcopy(c.POLICY)
        policy['approved_modules']['golang.org/x/sys']={'version':'v0.51.0'}
        policy['target_modules']={'linux-amd64':['golang.org/x/crypto','golang.org/x/sys'],'linux-arm64':['golang.org/x/crypto']}
        with patch.object(c,'POLICY',policy):
            self.assertEqual(len(c.expected_modules('linux','amd64')),2)
            self.assertEqual(len(c.expected_modules('linux','arm64')),1)
    def test_no_scanner_blocks(self):
        with tempfile.TemporaryDirectory() as d,patch.object(c,'check'),patch.object(c,'go_version',return_value='1.27.5'),patch.object(c.shutil,'which',return_value=None):
            with self.assertRaisesRegex(ValueError,'govulncheck unavailable'): c.gate(pathlib.Path(d))
    def test_old_go_blocks(self):
        with tempfile.TemporaryDirectory() as d,patch.object(c,'check'),patch.object(c,'go_version',return_value='1.23.2'),patch.object(c.shutil,'which',return_value=None):
            with self.assertRaisesRegex(ValueError,'Go toolchain below'): c.gate(pathlib.Path(d))
if __name__=='__main__': unittest.main(verbosity=2)

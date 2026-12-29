import io
import json
import os
from unittest.mock import patch
from pathlib import Path
import tempfile
import unittest

import mcp_files as helper


class FileTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.fd = os.open(tmp.name, helper.DIR)
        self.addCleanup(os.close, self.fd)
        self.file = self.root / 'records.json'
        self.file.write_text('[]')

    def request(self, tool='read_file', **args):
        return helper.file_request(self.fd, self.file.name, dict(tool=tool, **args))

    def test_authorized_write_paths(self):
        for name, allowed in [('settings.json', True), ('business-pricing.json', True),
                              ('package.json', False), ('business-api-key.json', False), ('notes.txt', False)]:
            with self.subTest(name=name):
                self.file = self.root / name
                self.file.write_text('{}')
                req = dict(tool='update_file', path='/srv/app/data/' + name,
                           text='{"price":42}', version=self.request()['version'])
                with patch.object(helper.sys, 'stdin', io.StringIO(json.dumps(req))), \
                     patch.object(helper.sys, 'stdout', io.StringIO()), \
                     patch.object(helper, 'directory', side_effect=lambda *_: os.dup(self.fd)) as directory:
                    if allowed:
                        helper.main()
                        self.assertEqual(self.file.read_text(), req['text'])
                    else:
                        with self.assertRaises(ValueError):
                            helper.main()
                        directory.assert_not_called()
                        self.assertEqual(self.file.read_text(), '{}')

    def test_versioned_replace(self):
        old = self.request()['version']
        new = self.request('update_file', text='[42]', version=old)
        self.assertEqual(new['version'], self.request()['version'])
        with self.assertRaises(ValueError):
            self.request('update_file', text='[]', version=old)
        self.assertEqual(self.file.read_text(), '[42]')
        self.assertEqual(list(self.root.iterdir()), [self.file])

    def test_links_modes_and_bounds(self):
        alias = self.root / 'alias'
        os.link(self.file, alias)
        with self.assertRaises(ValueError):
            self.request()
        self.file.unlink()
        self.file.symlink_to(alias)
        with self.assertRaises(OSError):
            self.request()
        self.file.unlink()
        self.file.write_text('[]')
        self.file.chmod(0o755)
        with self.assertRaises(ValueError):
            self.request()
        self.file.chmod(0o600)
        self.file.write_bytes(b'x' * (helper.LIMIT + 1))
        with self.assertRaises(ValueError):
            self.request()

    def test_deployment_stays_in_directory(self):
        app = self.root / 'web'
        app.mkdir()
        (app / 'compose.yaml').touch()
        alias = self.root / 'web-alias'
        alias.symlink_to(app)
        self.assertEqual(helper.listing(self.fd, 'find_deployment', 'web'), [{'name': 'web', 'directory': True}])
        with self.assertRaises(OSError):
            helper.directory(alias.parts[1:])


if __name__ == '__main__':
    unittest.main()

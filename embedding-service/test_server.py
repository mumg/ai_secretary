import importlib.util
import json
from pathlib import Path
import threading
import unittest
from urllib.error import HTTPError
from urllib.request import Request, urlopen

spec = importlib.util.spec_from_file_location('embedding_server', Path(__file__).with_name('server.py'))
service = importlib.util.module_from_spec(spec)
spec.loader.exec_module(service)


class FakeModel:
    def tokenizer(self, inputs, **kwargs):
        return {'input_ids': [[1] * (8193 if text == 'long' else 2) for text in inputs]}

    def encode(self, inputs, **kwargs):
        class Vectors:
            def tolist(self):
                return [[1.0] + [0.0] * 767 for _ in inputs]
        return Vectors()


class TestEmbeddingService(unittest.TestCase):
    def setUp(self):
        self.server = service.ThreadingHTTPServer(('127.0.0.1', 0), service.Handler)
        self.server.model = FakeModel()
        self.server.token = 'test-only-token'
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()
        self.addCleanup(self.server.server_close)
        self.addCleanup(self.server.shutdown)

    def request(self, inputs, token='test-only-token'):
        body = json.dumps({'model': service.MODEL, 'input': inputs}).encode()
        req = Request(f'http://127.0.0.1:{self.server.server_port}/v1/embeddings', data=body,
                      headers={'Authorization': 'Bearer ' + token, 'Content-Type': 'application/json'})
        try:
            with urlopen(req, timeout=3) as response:
                return response.status, json.load(response)
        except HTTPError as response:
            with response:
                return response.code, json.load(response)

    def test_contract_and_auth(self):
        self.assertEqual(self.request(['sample'], token='wrong')[0], 401)
        status, data = self.request(['sample', 'second'])
        self.assertEqual(status, 200)
        self.assertEqual([r['index'] for r in data['data']], [0, 1])
        self.assertEqual(len(data['data'][0]['embedding']), 768)
        self.assertEqual(data['revision'], service.REVISION)

    def test_limits_and_busy_worker(self):
        for inputs in ([], [''] , ['sample'] * 17, ['long']):
            self.assertEqual(self.request(inputs)[0], 422)
        with service.LOCK:
            self.assertEqual(self.request(['sample'])[0], 503)
        self.assertEqual(self.request(['sample'])[0], 200)


if __name__ == '__main__':
    unittest.main()

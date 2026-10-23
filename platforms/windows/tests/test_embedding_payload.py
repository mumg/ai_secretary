import hashlib
import json
from pathlib import Path
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import embedding_payload


class BundledEmbeddingTests(unittest.TestCase):
    def test_pinned_weights_are_verified_after_copy(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            data = b'synthetic-model'
            model = dict(repo='ggml-org/embeddinggemma-2-GGUF', revision='a'*40,
                         filename='embeddinggemma-2-BF16.gguf', bytes=len(data), sha256=hashlib.sha256(data).hexdigest())
            (root/'model.json').write_text(json.dumps(model))
            source = root/'downloaded.gguf';source.write_bytes(data)
            def download(entry, cache):
                self.assertEqual(entry['url'],f"https://huggingface.co/{model['repo']}/resolve/{model['revision']}/{model['filename']}")
                self.assertEqual(entry['sha256'],model['sha256'])
                return source
            embedding_payload.bundle_model(root,root/'cache',download)
            self.assertEqual((root/'model.gguf').read_bytes(),data)
            source.write_bytes(b'x'*len(data))
            with self.assertRaises(ValueError):
                embedding_payload.bundle_model(root,root/'cache',download)
            self.assertFalse((root/'model.gguf').exists())

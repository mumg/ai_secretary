#!/usr/bin/env python3
"""Dedicated text-only EmbeddingGemma 2 service. No generative inference."""
import hmac
import json
import os
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

MODEL = 'google/embeddinggemma-2'
REVISION = os.environ.get('RAG_EMBEDDING_REVISION', '914f7f89142e33e77833254d9c9b90c3cef7303b')
LOCK = threading.Lock()


def validate_request(body):
    if not isinstance(body, dict) or body.get('model') != MODEL:
        raise ValueError('Unsupported model')
    inputs = body.get('input')
    if not isinstance(inputs, list) or not 1 <= len(inputs) <= 16:
        raise ValueError('Expected 1 to 16 inputs')
    if any(not isinstance(s, str) or not s.strip() or len(s) > 16000 for s in inputs):
        raise ValueError('Invalid input')
    if body.get('dimensions', 768) != 768 or body.get('encoding_format', 'float') != 'float':
        raise ValueError('Only 768-dimensional float embeddings are supported')
    return inputs


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass  # Never log request bodies or credentials.

    def reply(self, status, data):
        raw = json.dumps(data, allow_nan=False).encode()
        self.send_response(status)
        self.send_header('Content-Type', 'application/json')
        self.send_header('Content-Length', str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_GET(self):
        if self.path == '/health':
            self.reply(200, {'status': 'ok', 'model': MODEL, 'revision': REVISION})
        else:
            self.reply(404, {'error': 'Not found'})

    def do_POST(self):
        if self.path != '/v1/embeddings':
            self.reply(404, {'error': 'Not found'})
            return
        if self.server.token and not hmac.compare_digest(self.headers.get('Authorization', ''), 'Bearer ' + self.server.token):
            self.reply(401, {'error': 'Unauthorized'})
            return
        try:
            size = int(self.headers.get('Content-Length', '0'))
            if size <= 0 or size > 1024 * 1024:
                self.reply(413, {'error': 'Invalid request size'})
                return
            inputs = validate_request(json.loads(self.rfile.read(size)))
        except (ValueError, TypeError):
            self.reply(422, {'error': 'Invalid embedding request'})
            return
        if not LOCK.acquire(blocking=False):
            self.reply(503, {'error': 'Embedding worker busy'})
            return
        try:
            # Reject oversize input instead of silently dropping its tail.
            lengths = self.server.model.tokenizer(inputs, truncation=False, add_special_tokens=True)['input_ids']
            if any(len(tokens) > 8192 for tokens in lengths):
                self.reply(422, {'error': 'Input exceeds model context'})
                return
            values = self.server.model.encode(inputs, batch_size=16, normalize_embeddings=True,
                                             show_progress_bar=False, prompt='').tolist()
            self.reply(200, {'object': 'list', 'model': MODEL, 'revision': REVISION,
                             'data': [{'object': 'embedding', 'index': i, 'embedding': vector}
                                      for i, vector in enumerate(values)]})
        except Exception:
            self.reply(503, {'error': 'Embedding inference failed'})
        finally:
            LOCK.release()


class TextEncoder:
    """Text backbone with the model's masked mean pooling and L2 normalization."""
    def __init__(self):
        import torch
        from transformers import AutoConfig, AutoModel, AutoTokenizer
        self.torch = torch
        self.device = os.environ.get('EMBEDDING_DEVICE', 'cpu')
        self.tokenizer = AutoTokenizer.from_pretrained(MODEL, revision=REVISION)
        config = AutoConfig.from_pretrained(MODEL, revision=REVISION)
        config.vision_config = None
        config.audio_config = None
        self.model = AutoModel.from_pretrained(MODEL, revision=REVISION,
            config=config, dtype=torch.float32).to(self.device).eval()

    def encode(self, inputs, **_):
        torch = self.torch
        with torch.inference_mode():
            tokens = self.tokenizer(inputs, padding=True, truncation=False,
                                    return_tensors='pt').to(self.device)
            hidden = self.model(**tokens).last_hidden_state
            mask = tokens['attention_mask'].unsqueeze(-1).to(hidden.dtype)
            pooled = (hidden * mask).sum(dim=1) / mask.sum(dim=1).clamp(min=1)
            return torch.nn.functional.normalize(pooled, p=2, dim=1).cpu()


def main():
    token_file = os.environ.get('RAG_EMBEDDING_KEY_FILE', '')
    token = open(token_file, encoding='utf-8').read().strip() if token_file else ''
    model = TextEncoder()
    server = ThreadingHTTPServer((os.environ.get('EMBEDDING_HOST', '127.0.0.1'),
                                 int(os.environ.get('EMBEDDING_PORT', '8090'))), Handler)
    server.model = model
    server.token = token
    server.serve_forever()


if __name__ == '__main__':
    main()

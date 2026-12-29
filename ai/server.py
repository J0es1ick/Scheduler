import argparse
import json
import re
import socket
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from socketserver import TCPServer
from zipfile import BadZipFile

from ai.inference import parse_request
from ai.runtime import Model

MAX_BODY = 16384


class Handler(BaseHTTPRequestHandler):
    def setup(self):
        super().setup()
        self.connection.settimeout(3)

    def log_message(self, fmt, *args):
        pass

    def send_json(self, code, payload):
        body = json.dumps(payload, allow_nan=False).encode("utf-8")
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Cache-Control", "no-store")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path != "/healthz":
            return self.send_json(404, {"error": "not found"})
        self.send_json(200, {"version": self.server.current().version})

    def do_POST(self):
        candidate = re.fullmatch(r"/v1/candidate/([0-9a-f]{64})", self.path)
        if self.path != "/v1/parse" and not candidate:
            return self.send_json(404, {"error": "not found"})
        if self.headers.get_content_type() != "application/json":
            return self.send_json(415, {"error": "expected JSON"})
        try:
            if "Transfer-Encoding" in self.headers or len(self.headers.get_all("Content-Length", [])) != 1:
                raise ValueError
            length = int(self.headers["Content-Length"])
            if not 0 < length <= MAX_BODY:
                return self.send_json(413, {"error": "request size"})
            body = self.rfile.read(length)
            if len(body) != length:
                raise ValueError
            payload = json.loads(body.decode("utf-8"))
            model = self.server.current(candidate[1] if candidate else None)
            result = parse_request(model, payload)
        except (ValueError, RecursionError, OSError, BadZipFile, KeyError, EOFError):
            return self.send_json(400, {"error": "invalid request"})
        self.send_json(200, result)


class Server(HTTPServer):
    def current(self, candidate=None):
        try:
            return self.load_version(candidate)
        except (ValueError, OSError, BadZipFile, KeyError, EOFError):
            if candidate:
                raise
            return self.model

    def load_version(self, candidate):
        if not self.registry:
            if candidate:
                raise ValueError("registry not configured")
            return self.model
        version = candidate
        if not candidate:
            try:
                version = (self.registry / "active").read_text(encoding="ascii").strip()
            except FileNotFoundError:
                return self.model
        if not re.fullmatch("[a-f0-9]{64}", version):
            raise ValueError("invalid version")
        if version == self.model.version:
            return self.model
        model = Model.load(self.registry / (version + ".npz"))
        if model.version != version:
            raise ValueError("incorrect model file")
        if not candidate:
            self.model = model
        return model

    def server_bind(self):
        if self.address_family == socket.AF_INET:
            super().server_bind()
        else:
            TCPServer.server_bind(self)

    def __init__(self, model, port, registry=None, socket_path=None):
        self.registry = registry
        self.model = model
        if socket_path is None:
            super().__init__(("127.0.0.1", port), Handler)
            return
        self.address_family = socket.AF_UNIX
        if socket_path.is_socket():
            with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as probe:
                probe.settimeout(1)
                try:
                    probe.connect(str(socket_path))
                except ConnectionRefusedError:
                    socket_path.unlink()
                else:
                    raise RuntimeError("model socket is in use")
        super().__init__(str(socket_path), Handler)
        socket_path.chmod(0o660)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--model", type=Path, required=True)
    endpoint = parser.add_mutually_exclusive_group()
    endpoint.add_argument("--port", type=int, default=8791)
    endpoint.add_argument("--socket", type=Path)
    parser.add_argument("--registry", type=Path)
    args = parser.parse_args()
    with Server(Model.load(args.model), args.port, args.registry, args.socket) as httpd:
        print(args.socket or f"http://127.0.0.1:{httpd.server_port}", flush=True)
        try:
            httpd.serve_forever()
        except KeyboardInterrupt:
            pass


if __name__ == "__main__":
    main()

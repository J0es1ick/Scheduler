import ast
import unittest
from pathlib import Path


def imports(tree):
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            yield from (item.name for item in node.names)
        elif isinstance(node, ast.ImportFrom):
            if node.module == "ai":
                yield from ("ai." + item.name for item in node.names)
            elif node.module:
                yield node.module


class InferenceBoundariesTest(unittest.TestCase):
    def test_inference_is_independent_of_training_and_transport(self):
        root = Path(__file__).resolve().parents[2]
        sources = [root / name for name in ("schema.py", "runtime.py", "inference.py")]
        for package in ("dialogue", "model"):
            sources.extend((root / package).rglob("*.py"))
        forbidden = (
            "ai.automation",
            "ai.evaluation",
            "ai.release",
            "ai.server",
            "ai.training",
            "ai.worker",
            "http.server",
            "psycopg",
        )
        for path in sources:
            with self.subTest(path=path.relative_to(root)):
                tree = ast.parse(path.read_text(encoding="utf-8"))
                for name in imports(tree):
                    for layer in forbidden:
                        self.assertFalse(name == layer or name.startswith(layer + "."), name)

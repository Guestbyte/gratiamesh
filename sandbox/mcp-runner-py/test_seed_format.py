#!/usr/bin/env python3
"""Tests for seed.json format compatibility (legacy vs operator flat snapshot)."""

import json
import tempfile
import unittest
from pathlib import Path
import importlib.util
import os
import sys

ROOT = Path(__file__).resolve().parent
MAIN = ROOT / "main.py"


def load_main_module():
    spec = importlib.util.spec_from_file_location("mcp_main", MAIN)
    mod = importlib.util.module_from_spec(spec)
    assert spec.loader is not None
    spec.loader.exec_module(mod)
    return mod


class SeedFormatTests(unittest.TestCase):
    def test_flat_snapshot_seed(self):
        mod = load_main_module()
        payload = {
            "name": "murcia-tourism",
            "commands": [{"name": "x", "source_code": "def execute(i): return {}"}],
        }
        with tempfile.TemporaryDirectory() as tmp:
            seed_path = Path(tmp) / "seed.json"
            seed_path.write_text(json.dumps(payload), encoding="utf-8")
            mod.SEED_FILE = str(seed_path)
            mod.SANDBOX_NAME = "murcia-tourism"
            sandbox = mod.load_sandbox_from_seed_file()
            self.assertEqual(sandbox["name"], "murcia-tourism")
            self.assertEqual(len(sandbox["commands"]), 1)

    def test_legacy_sandboxes_array_seed(self):
        mod = load_main_module()
        payload = {
            "sandboxes": [
                {
                    "name": "poc-python",
                    "commands": [{"name": "add", "source_code": "def execute(i): return {}"}],
                }
            ]
        }
        with tempfile.TemporaryDirectory() as tmp:
            seed_path = Path(tmp) / "seed.json"
            seed_path.write_text(json.dumps(payload), encoding="utf-8")
            mod.SEED_FILE = str(seed_path)
            mod.SANDBOX_NAME = "poc-python"
            sandbox = mod.load_sandbox_from_seed_file()
            self.assertEqual(sandbox["name"], "poc-python")


if __name__ == "__main__":
    unittest.main(verbosity=2)

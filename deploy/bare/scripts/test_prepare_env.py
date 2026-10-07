import os
import pathlib
import tempfile
import unittest

from prepare_env import is_strong_jwt_secret, prepare_env


class PrepareEnvTests(unittest.TestCase):
    def test_first_prepare_generates_strong_secret_and_reuses_it(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = pathlib.Path(tmp)
            example = root / "env.dev.example"
            target = root / ".env"
            root_env = root / "root.env"
            example.write_text("JWT_SECRET=\nPORT=8080\n")
            root_env.write_text("OPENROUTER_API_KEY=test-provider-key\n")

            prepare_env(example, target, root_env)
            first = target.read_text()
            first_secret = next(line.split("=", 1)[1] for line in first.splitlines() if line.startswith("JWT_SECRET="))
            self.assertTrue(is_strong_jwt_secret(first_secret))
            self.assertEqual(target.stat().st_mode & 0o777, 0o600)
            self.assertIn("OPENROUTER_API_KEY=test-provider-key", first)

            prepare_env(example, target, root_env)
            second = target.read_text()
            second_secret = next(line.split("=", 1)[1] for line in second.splitlines() if line.startswith("JWT_SECRET="))
            self.assertEqual(first_secret, second_secret)

    def test_replaces_public_placeholder_without_echoing_value(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = pathlib.Path(tmp)
            example = root / "env.dev.example"
            target = root / ".env"
            example.write_text("JWT_SECRET=dev-secret-change-in-prod-xxxxxxxxxx\n")
            target.write_text("JWT_SECRET=dev-secret-change-in-prod-xxxxxxxxxx\n")
            os.chmod(target, 0o600)

            prepare_env(example, target, root / "missing-root-env")
            secret = next(line.split("=", 1)[1] for line in target.read_text().splitlines() if line.startswith("JWT_SECRET="))
            self.assertTrue(is_strong_jwt_secret(secret))
            self.assertNotIn("dev-secret-change-in-prod", secret)

    def test_placeholder_or_short_secret_is_not_strong(self):
        self.assertFalse(is_strong_jwt_secret("dev-secret-change-in-prod-xxxxxxxxxx"))
        self.assertFalse(is_strong_jwt_secret("short"))


if __name__ == "__main__":
    unittest.main()

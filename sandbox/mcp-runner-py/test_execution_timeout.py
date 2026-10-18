import unittest

from main import DEFAULT_EXECUTION_TIMEOUT_SEC, run_execute_with_timeout


SLEEP_SOURCE = """
def execute(input: dict) -> dict:
    import time
    time.sleep(10)
    return {"ok": True}
"""

FAST_SOURCE = """
def execute(input: dict) -> dict:
    return {"ok": True, "value": 1}
"""


class ExecutionTimeoutTest(unittest.TestCase):
    def test_fast_command_completes(self):
        result = run_execute_with_timeout(FAST_SOURCE, {}, 5)
        self.assertEqual(result["ok"], True)

    def test_slow_command_killed(self):
        with self.assertRaises(TimeoutError):
            run_execute_with_timeout(SLEEP_SOURCE, {}, 1)


if __name__ == "__main__":
    unittest.main()

"""Which calls the SDK treats as input: request ids, retries, cancellation."""

import os
import sys
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

import hcu_sdk as hcu  # noqa: E402


def ax(*steps):
    return {"mode": "act", "actions": [{"type": step} for step in steps]}


def gui(*steps):
    return {"actions": [{"type": step} for step in steps]}


class InputStepTests(unittest.TestCase):
    def test_every_input_step_is_input_in_both_tools(self):
        for step in sorted(hcu._INPUT_STEPS):
            with self.subTest(step=step):
                self.assertTrue(hcu._may_emit_input("AX", ax(step)))
                self.assertTrue(hcu._may_emit_input("GUI", gui(step)))
                self.assertIn("request_id", hcu._call_params("AX", ax(step), None, None))

    def test_looking_and_waiting_are_not_input(self):
        for args in (gui("screenshot"), gui("zoom"), gui("wait"), ax("wait"), ax("wait", "wait")):
            with self.subTest(args=args):
                tool = "AX" if "mode" in args else "GUI"
                self.assertFalse(hcu._may_emit_input(tool, args))
                self.assertNotIn("request_id", hcu._call_params(tool, args, None, None))

    def test_reads_are_never_input(self):
        for mode in ("apps", "observe", "find", "read"):
            self.assertFalse(hcu._may_emit_input("AX", {"mode": mode}))

    def test_one_input_step_makes_the_call_input(self):
        self.assertTrue(hcu._may_emit_input("AX", ax("wait", "click", "wait")))
        self.assertTrue(hcu._may_emit_input("GUI", gui("zoom", "type")))

    def test_explicit_request_id_is_kept(self):
        params = hcu._call_params("AX", ax("wait"), "mine", None)
        self.assertEqual(params["request_id"], "mine")


if __name__ == "__main__":
    unittest.main()

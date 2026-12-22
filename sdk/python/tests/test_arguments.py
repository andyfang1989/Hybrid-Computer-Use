"""Arguments outside the contract's bounds fail before anything is sent."""

import os
import sys
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

import hcu_sdk as hcu  # noqa: E402


class ArgumentTests(unittest.TestCase):
    def setUp(self):
        self.calls = []

        def transport(method, params):
            self.calls.append(params)
            return {"ok": True, "op": "test", "timing_ms": {}}

        self.desktop = hcu.Desktop(transport)

    def assertRefused(self, call, message):
        with self.assertRaises(ValueError) as caught:
            call()
        self.assertIn(message, str(caught.exception))
        self.assertEqual(self.calls, [], "a refused call reached the transport")

    def test_find_limit_out_of_range(self):
        for limit in (0, -3, 500):
            with self.subTest(limit=limit):
                self.assertRefused(lambda: self.desktop.find("w1", role="button", limit=limit), "limit")

    def test_scroll_pages_out_of_range_or_not_a_number(self):
        for pages in (0, -1, 1000, "2"):
            with self.subTest(pages=pages):
                self.assertRefused(lambda: self.desktop.scroll("r1", "down", pages=pages), "pages")

    def test_wait_timeout_out_of_range(self):
        for timeout in (0, -5, 10 ** 6):
            with self.subTest(timeout=timeout):
                self.assertRefused(lambda: self.desktop.wait({"window": "Saved", "timeout_ms": timeout}),
                                   "timeout_ms")

    def test_type_without_text(self):
        self.assertRefused(lambda: self.desktop.type(""), "type needs text")

    def test_a_bad_step_stops_the_whole_act(self):
        self.assertRefused(lambda: self.desktop.act([
            {"type": "click", "ref": "r1"},
            {"type": "wait", "window": "Saved", "timeout_ms": 0},
        ]), "actions[1]")

    def test_valid_arguments_are_sent_unchanged(self):
        self.desktop.find("w1", role="button", limit=20)
        self.desktop.scroll("r1", "down", pages=3)
        self.desktop.wait({"window": "Saved", "timeout_ms": 500})
        self.desktop.type("hello", ref="r2")
        self.assertEqual(len(self.calls), 4)
        self.assertEqual(self.calls[0]["args"]["limit"], 20)
        self.assertEqual(self.calls[1]["args"]["actions"][0]["pages"], 3)


if __name__ == "__main__":
    unittest.main()

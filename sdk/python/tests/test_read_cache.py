"""Repeated AX reads come from the Desktop's cache until input is sent."""

import os
import sys
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

import hcu_sdk as hcu  # noqa: E402


class ReadCacheTests(unittest.TestCase):
    def setUp(self):
        self.calls = []

        def transport(method, params):
            self.calls.append(params)
            mode = params["args"].get("mode")
            return {"ok": True, "op": mode, "timing_ms": {}, "serial": len(self.calls)}

        self.transport = transport
        self.desktop = hcu.Desktop(transport)

    def test_repeated_reads_reach_the_daemon_once(self):
        first = self.desktop.observe("w1")
        again = self.desktop.observe("w1")
        self.desktop.apps()
        self.desktop.apps()
        self.desktop.find("w1", role="button")
        self.desktop.find("w1", role="button")
        self.assertEqual(len(self.calls), 3)
        self.assertEqual(first.serial, again.serial)

    def test_different_arguments_are_different_reads(self):
        self.desktop.observe("w1")
        self.desktop.observe("w1", observe="tree", scope="content")
        self.desktop.find("w1", role="button")
        self.desktop.find("w1", role="text")
        self.assertEqual(len(self.calls), 4)

    def test_input_clears_the_cache(self):
        self.desktop.observe("w1")
        self.desktop.click("r1")
        self.desktop.observe("w1")
        self.desktop.type("hello", ref="r2")
        self.desktop.observe("w1")
        self.assertEqual([call["args"]["mode"] for call in self.calls],
                         ["observe", "act", "observe", "act", "observe"])

    def test_since_and_clear_cache_force_a_fresh_read(self):
        self.desktop.observe("w1")
        self.desktop.call("AX", {"mode": "observe", "window": "w1"}, since="s1")
        self.desktop.clear_cache()
        self.desktop.observe("w1")
        self.assertEqual(len(self.calls), 3)

    def test_cache_can_be_turned_off(self):
        desktop = hcu.Desktop(self.transport, cache_reads=False)
        desktop.observe("w1")
        desktop.observe("w1")
        self.assertEqual(len(self.calls), 2)


if __name__ == "__main__":
    unittest.main()

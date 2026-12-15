import contextlib
import io
import json
import pathlib
import tempfile
import unittest

import archive
import verify


class ArchiveTests(unittest.TestCase):
    def setUp(self):
        work = tempfile.TemporaryDirectory()
        self.addCleanup(work.cleanup)
        self.root = pathlib.Path(work.name)
        self.destination = self.root / "records"
        self.destination.mkdir()
        self.session = "test-a"
        self.start = "2026-01-03T10:20:30.000Z"

    def write(self, name, start, events):
        path = self.root / name
        rows = [("session_meta", {"id": self.session, "cwd": str(archive.ROOT)}), *events]
        path.write_text("".join(archive.encode({"timestamp": start, "type": t, "payload": p})
                                for t, p in rows))
        with contextlib.redirect_stdout(io.StringIO()):
            archive.export(path, self.destination)
            target = archive.target_for(self.destination, self.session, start)
            verify.check(target)
        return target

    def test_continuations(self):
        initial = self.write("first", self.start, [])
        first = initial.read_bytes()
        later = "2026-01-03T10:22:30.000Z"
        newest = self.write("next", later, [])
        second = newest.read_bytes()
        self.assertNotEqual(initial, newest)
        self.write("next", later, [("event_msg", {"type": "task_started"})])
        self.assertTrue(newest.read_bytes().startswith(second))
        self.assertEqual(initial.read_bytes(), first)
        with self.assertRaises(RuntimeError):
            self.write("next", later, [("event_msg", {"type": "task_complete"})])
        self.assertEqual(len(list(self.destination.glob("*.jsonl"))), 2)

    def test_record_boundary(self):
        def message(role, text, phase=None):
            return "response_item", {"type": "message", "role": role, "phase": phase,
                                      "content": [{"type": "text", "text": text}]}
        result = self.write("first", self.start, [
            message("user", "original\nline two"),
            message("assistant", "excluded"),
            message("system", "excluded"),
            message("developer", "excluded"),
            message("assistant", "public", "commentary"),
            ("compacted", {"window_id": "w", "replacement_history": ["excluded"]}),
            ("response_item", {"type": "function_call", "call_id": "id", "arguments": "data"}),
            ("response_item", {"type": "function_call_output", "call_id": "id", "output": "error"}),
            ("token_usage_record", {"usage": {"total_tokens": 25, "irrelevant": "excluded"}}),
        ])
        self.assertNotIn("excluded", result.read_text())
        rows = [json.loads(row)["payload"] for row in result.read_text().splitlines()]
        self.assertEqual(len(rows), 7)
        self.assertEqual(rows[1]["content"][0]["text"], "original\nline two")
        self.assertEqual(rows[3], {"window_id": "w"})
        self.assertEqual(rows[5]["output"], "error")
        self.assertEqual(rows[6]["usage"], {"total_tokens": 25})


if __name__ == "__main__":
    unittest.main()

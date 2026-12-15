import collections
import hashlib
import json
import re
from archive import COUNTERS, SESSIONS, sanitize, target_for


def check(path):
    data = path.read_bytes()
    index = json.loads(path.with_suffix(".json").read_text())
    first = json.loads(data.split(b"\n", 1)[0])
    assert first["type"] == "session_meta"
    assert first["payload"]["id"] == index["session"]
    assert first["timestamp"] == index["started"]
    assert path == target_for(path.parent, index["session"], index["started"])
    assert index["sha256"] == hashlib.sha256(data).hexdigest()
    counts = collections.Counter()
    calls = set()
    prior = 0
    for line in data.splitlines():
        item = json.loads(line)
        assert item["line"] > prior
        prior = item["line"]
        body = item["payload"]
        key = body.get("role", body.get("type", item["type"]))
        counts[key] += 1
        assert body == sanitize(body), (path, prior, "residual private identifier")
        assert not re.search(rb"/(?:private/)?var/folders/[a-z0-9]{2}/[a-z0-9_]{20,}/", line)
        if item["type"] == "response_item":
            if body["type"] == "message":
                assert body["role"] in ("user", "assistant")
                if body["role"] == "assistant":
                    assert body["phase"] in ("commentary", "final_answer")
            elif body["type"] in ("function_call", "custom_tool_call"):
                calls.add(body["call_id"])
            else:
                assert body["type"] in ("function_call_output", "custom_tool_call_output")
                assert body["call_id"] in calls, (prior, "missing call")
                calls.discard(body["call_id"])
        elif item["type"] == "token_usage_record":
            for k in ("usage", "turn_token_usage", "thread_token_usage"):
                assert set(body.get(k, {})).issubset(COUNTERS)
        else:
            assert item["type"] in ("session_meta", "turn_context", "compacted", "event_msg")
    assert counts == index["counts"] and sum(counts.values()) == index["events"]
    assert item["timestamp"] == index["through"]
    print(path.name, sum(counts.values()), "events,", len(calls), "calls without a result at cutoff")


if __name__ == "__main__":
    files = sorted(SESSIONS.glob("*.jsonl"))
    assert files, "no session records"
    for path in files:
        check(path)

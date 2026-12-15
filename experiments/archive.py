import argparse
import collections
import hashlib
import json
import os
import pathlib
import re
import socket
import tempfile

ROOT = pathlib.Path(__file__).resolve().parents[1]
SESSIONS = ROOT / "experiments" / "sessions"
COUNTERS = ("input_tokens", "cached_input_tokens", "cache_write_input_tokens",
            "output_tokens", "reasoning_output_tokens", "total_tokens")
MASKS = [
    (re.compile(r"(?i)\b[\w.-]+-MacBook(?:-[\w.]+)*"), "<host>"),
    (re.compile(r"(?:/private)?/var/folders/[^/\s]+/[^/\s]+/[A-Z]/?"), "<temp>/"),
    (re.compile(r"/(?:Users|home)/[^/\s'\"\\]+"), "<home>"),
    (re.compile(r"(?i)\b(?:[a-z][\w+.-]*://)[^/\s@]+@"), "<redacted-auth>@"),
    (re.compile(r"(?i)\b(authorization:\s*(?:bearer|basic)\s+)\S+"), r"\1<redacted>"),
    (re.compile(r"(?i)\b(api[_-]?key|password|access_token|secret|auth_token)\s*[:=]\s*['\"]?[\w./+=-]{6,}"), r"\1=<redacted>"),
    (re.compile(r"\b(?:sk-[a-zA-Z0-9_-]{16,}|gh[pousr]_[a-zA-Z0-9_]{20,}|AKIA[A-Z0-9]{16})\b"), "<redacted>"),
    (re.compile(r"-----BEGIN [\w ]*PRIVATE KEY-----.*?-----END [\w ]*PRIVATE KEY-----", re.S), "<redacted>"),
    (re.compile(r"\b(?!(?:codex|noreply)@openai\.com\b|test@example\.invalid\b)[\w.+-]+@[\w.-]+\.[A-Za-z]{2,}\b"), "<email>"),
]
for value in (socket.gethostname(), pathlib.Path.home().name):
    if len(value) >= 3 and value not in ("root", "user", "admin"):
        MASKS.append((re.compile(r"(?i)(?<!\w)" + re.escape(value) + r"(?!\w)"), "<local-user>"))


def sanitize(value):
    if isinstance(value, dict):
        return {key: sanitize(data) for key, data in value.items()}
    if isinstance(value, list):
        return [sanitize(item) for item in value]
    if isinstance(value, str):
        for pattern, replacement in MASKS:
            value = pattern.sub(replacement, value)
    return value


def keep(data, *keys):
    return {key: data[key] for key in keys if key in data}


def text_blocks(content):
    if isinstance(content, str):
        return content
    return [keep(block, "type", "text") for block in content
            if isinstance(block, dict) and block.get("type") in ("input_text", "output_text", "text")]


def project_event(event, web):
    body = event["payload"]
    kind = event["type"]
    action = body.get("type")
    if kind == "session_meta":
        return keep(body, "session_id", "id", "timestamp", "cli_version", "model_provider")
    if kind == "turn_context":
        return keep(body, "turn_id", "root_turn_id", "model", "effort")
    if kind == "token_usage_record":
        record = keep(body, "thread_id", "session_id", "turn_id", "root_turn_id", "response_id", "model")
        for field in ("usage", "turn_token_usage", "thread_token_usage"):
            if body.get(field):
                record[field] = keep(body[field], *COUNTERS)
        return record
    if kind == "compacted":
        return keep(body, "window_number", "first_window_id", "previous_window_id", "window_id", "compaction_response_id")
    if kind == "event_msg":
        if action in ("task_started", "task_complete"):
            out = keep(body, "type", "turn_id", "root_turn_id", "started_at", "completed_at",
                       "duration_ms", "time_to_first_token_ms", "model_context_window")
            error = body.get("error")
            if isinstance(error, str):
                out["error"] = error
            elif isinstance(error, dict):
                out["error"] = keep(error, "message", "code", "type")
            return out
        if action == "token_count" and body.get("info"):
            info = body["info"]
            out = keep(info, "last_usage_includes_reasoning", "model_context_window")
            for key in ("last_token_usage", "total_token_usage"):
                if info.get(key):
                    out[key] = keep(info[key], *COUNTERS)
            return {"type": action, "info": out}
    if kind != "response_item":
        return None
    if action == "message" and body.get("role") in ("assistant", "user"):
        if body.get("role") == "assistant" and body.get("phase") not in ("commentary", "final_answer"):
            return None
        out = keep(body, "type", "status", "id", "role", "phase")
        out["content"] = text_blocks(body["content"])
        if body.get("role") == "user":
            for block in out["content"]:
                if "<environment_context>" in block.get("text", ""):
                    block["text"] = block["text"].partition("<environment_context>")[0] + "[local environment omitted]"
        return out
    if action in ("custom_tool_call", "function_call"):
        if re.search(r"\bawait\s+tools\.web__run\s*\(", body.get("input", "")):
            web.add(body.get("call_id"))
        return keep(body, "type", "status", "id", "call_id", "name", "input", "arguments")
    if action in ("custom_tool_call_output", "function_call_output"):
        out = keep(body, "type", "status", "id", "call_id")
        if body.get("call_id") in web:
            out["output"] = "[third-party web page content omitted]"
        else:
            out["output"] = text_blocks(body.get("output", ""))
        return out
    return None


def encode(data):
    return json.dumps(data, ensure_ascii=False, separators=(",", ":")) + "\n"


def atomic(path, data):
    if path.exists() and path.read_bytes() == data:
        return
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as out:
        out.write(data)
    os.replace(out.name, path)


def target_for(destination, sid, started):
    suffix = re.sub(r"[^0-9TZ]", "", started)
    if not suffix:
        raise ValueError("Invalid session timestamp")
    primary = destination / (sid + ".jsonl")
    continuation = destination / (sid + "--" + suffix + ".jsonl")
    if continuation.exists():
        return continuation
    if primary.exists():
        with primary.open("rb") as current:
            if json.loads(current.readline())["timestamp"] != started:
                return continuation
    return primary


def export(path, destination):
    lines = []
    counts = collections.Counter()
    web = set()
    with path.open("rb") as source:
        header = json.loads(source.readline())
        meta = header.get("payload", {})
        if header.get("type") != "session_meta" or meta.get("cwd") != str(ROOT):
            return
        sid = meta.get("id", "")
        if not re.fullmatch(r"[a-zA-Z0-9-]+", sid):
            raise ValueError("Invalid session ID")
        source.seek(0)
        for i, line in enumerate(source, 1):
            if not line.endswith(b"\n"):
                break
            event = json.loads(line)
            body = project_event(event, web)
            if body is None:
                continue
            counts[body.get("role", body.get("type", event["type"]))] += 1
            item = {"line": i, "timestamp": event["timestamp"], "type": event["type"], "payload": sanitize(body)}
            lines.append(encode(item))
    started = header["timestamp"]
    target = target_for(destination, sid, started)
    data = "".join(lines).encode()
    if target.exists() and not data.startswith(target.read_bytes()):
        raise RuntimeError(f"Existing history has changed for {sid}. Review the differences in a separate output directory.")
    atomic(target, data)
    index = {"session": sid, "started": started, "events": len(lines), "through": json.loads(lines[-1])["timestamp"],
             "sha256": hashlib.sha256(data).hexdigest(), "counts": dict(sorted(counts.items()))}
    atomic(target.with_suffix(".json"), (json.dumps(index, indent=2) + "\n").encode())
    print(target.stem, index["events"], index["through"], index["sha256"])


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", type=pathlib.Path, default=SESSIONS)
    options = parser.parse_args()
    options.output.mkdir(parents=True, exist_ok=True)
    home = pathlib.Path(os.environ.get("CODEX_HOME", pathlib.Path.home() / ".codex"))
    for directory in ("sessions", "archived_sessions"):
        for path in sorted((home / directory).rglob("*.jsonl")):
            export(path, options.output)


if __name__ == "__main__":
    main()

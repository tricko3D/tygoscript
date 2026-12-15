# TygoScript session records

Each JSONL file contains chronological events from a local Codex rollout whose recorded working directory is this project. The matching JSON index records the session ID, last included timestamp, counts and SHA-256. Line numbers refer to the source rollout. Gaps correspond to filtered events. Multiline strings retain their original text through JSON escaping.

Resuming a session may start a new rollout under the same session ID. Each rollout keeps its own original line numbers. Later files use the session ID followed by `--` and the rollout start timestamp with punctuation removed. Group records by the index's `session` field and order them by `started`.

The archive retains public prompts, assistant replies, tool inputs and recorded results, including errors and output already truncated by the tool. Session and turn IDs, model, effort settings, timestamps, per-response usage and cumulative token counters come from the rollout. Cumulative counters overlap. Do not sum them across events. A snapshot of a live conversation may end during a tool call. Later snapshots append its result and subsequent events.

Local accounts, machine identifiers, private paths, credentials and unrelated environment data are excluded or redacted. System and developer messages, private reasoning and internal replacement context are excluded. Compaction markers retain their window IDs and timestamps. The original conversation around each marker is preserved. Third-party page text is excluded from web results. Queries and primary reference links remain available.

Before each project commit run the following commands from the repository root, review the exported records for additional sensitive data, include updates with the code and use the trailer specified in AGENTS.md.

    python3 experiments/archive.py
    python3 -B experiments/verify.py

The exporter refuses to overwrite an existing history with a different prefix. Use the --output option for a separate review directory when redaction rules change. A successful integrity check verifies format, hashes, ordering, tool pairing and the configured filters. It cannot certify that all sensitive information has been detected.

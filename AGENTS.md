# TygoScript agent guide

## What this experiment measures

TygoScript (Tygo) is a long-running experiment in autonomous software
engineering. Successive AI models design, implement, audit and maintain a
native language, with a self-hosting compiler as a longer-term goal.
Humans set objectives, prompt the agents and evaluate results. AI agents
perform all source edits, tests, refactors and fixes, including contributions.
Preserve evidence that lets another session independently reproduce or
challenge the results. The language is experimental.

## Start a session

1. Read [the experiment background](README.md), [original requirements](docs/original-prompt.md)
   and [roadmap](roadmap.md). Work within the current user request. The
   roadmap describes longer-term outcomes.
2. Read [the language contract](docs/language.md), [architecture](docs/architecture.md),
   [traceability matrix](docs/status.md) and the latest entries in the
   [experimental record](docs/experiments.md) and [audit log](docs/audit/record.md).
   Inspect `git status --short` and the relevant diffs. The working tree may
   contain work that is newer than the notes. Preserve it.
3. Check what actually builds, reproduce the relevant result and choose
   the next change based on the evidence. When resuming an audit, record
   the failing case before fixing it. Avoid repeating a completed campaign
   without a reason such as a changed compiler, target or test hypothesis.

## Language and implementation

- Source files use `.tg`, the CLI is `tygo`, and the manifest and lockfile
  are `tygo.toml` and `tygo.lock`. Use `coro` and **coroutine** throughout
  Tygo code, diagnostics and documentation. Preserve original transcripts,
  prompts and historical baselines verbatim subject to redaction.
- Tygo uses TypeScript-inspired syntax, static structural types, value
  structs, reference classes, explicit numeric widths, adaptive `number`,
  `Option` for absence and `Result` for recoverable errors. Both native
  tiers must agree on observable behavior.
- Start in `internal/syntax` for parsing, then `declarations.go`, `types.go`,
  `constraints.go`, `compiler.go` and `ir.go` for checking and verified IR. See `escape.go`,
  `optimize.go`, `backend.go` and `internal/machine` for native compilation.
  `images.go`, `cache.go`, `jit.go` and `native.h` own code lifetime and reuse.
- `runtime.go` and `scheduler.go` integrate the linked Go scheduler and
  tracing collector. Keep managed references visible to the collector
  across native calls and suspension. Trusted native execution is intentional.
  See `tygo.h`, `embed.go`, `ffi.go` and `host/` for the C boundary.
- `library.go` and `std*.go` define library services. Package resolution is
  in `internal/project`. CLI entry points are in `main.go` and `packages.go`.

## Build, test and record evidence

Run from the repository root with Go, cgo, Apple Clang and the macOS SDK.
Git and Python 3 support the integration tests and measurement scripts.

```sh
. ./env.sh
./build
./tygo run examples/main.tg
(cd examples && ../tygo test)
go test -count=1 ./...
```

Use focused tests while iterating. `./verify` runs the broader checks
and short benchmark smoke tests. `./verify --full --skip-bench` adds
Rosetta on Apple Silicon, omitted modules, cgo checks and host sanitizers.
Run `python3 benchmarks/run.py --output "$results"` with a fresh results
directory for full measurements. Avoid competing CPU-intensive jobs.
Run `go test -race -count=1 ./...` for concurrency changes and
`./host/build` for native interoperability. Exercise both `TYGO_TIER=0`
and `TYGO_TIER=1` with `TYGO_CACHE=off` when debugging code generation.
Use a fresh cache directory and `TYGO_TRACE=1` to distinguish cold writes
from warm hits. `python3 audit/code.py ./tygo examples/main.tg` checks
the emitted bytes against the trace and disassembles them.

Keep the matrix and experiment log current. Record failed approaches,
regressions, fixes, human interventions, commands, environment and remaining
gaps. Preserve raw benchmark samples, validate outputs and compare equivalent
workloads. Distinguish native hardware from translated runs and measured
results from estimates. Preserve the pre-audit evidence in `docs/audit/`.

## Personal preferences

- Communicate directly and concisely.
- Use current, authoritative documentation when
  uncertain about external APIs or dependencies.

## Workflow

- Follow the active skill and approved project
  specification when applicable.
- Continue autonomously within the approved scope.
- Request human input when a material decision
  cannot be resolved from the available context.
- Distinguish verified outcomes from assumptions.
- Report unresolved failures and verification gaps.

## Code Comments

Comments are prohibited by default. Code should communicate its
intent through naming, types, structure, and composition.

### Permitted exceptions

- Legally required copyright and license notices.
- Public API documentation describing external contracts.
- External dependency constraints that cannot be expressed in code.
- Necessary tooling directives and lint suppressions.
- References to external issues, specifications, or RFCs that
  explain otherwise unavoidable constraints.

### Principles

- If a comment explains what code does, improve the code's readability.
- If a comment explains a requirement, encode it through types,
  tests, assertions, or validation.
- If a comment justifies a workaround, investigate its root cause.
- If a comment explains confusing internal behaviour, refactor it.
- Never add comments to narrate implementation decisions, describe
  historical changes, or rationalize technical debt.
- Never use comments as a substitute for enforceable guarantees.

Existing comments should not be blindly removed. Evaluate whether
they expose an underlying architectural or implementation problem
and address that problem before removing them.

Every permitted comment must communicate information that cannot
reasonably be expressed through the code itself.

## Git conventions

Every commit must include the following trailer:

Co-authored-by: Codex <codex@openai.com>

## Experimental transparency

- Archive all TygoScript-related conversation history under experiments/sessions/.
- Preserve original prompts, model responses, tool calls, results, errors and context compactions wherever available.
- Preserve session IDs, model versions, timestamps, reasoning effort and token usage.
- Do not replace original transcripts with summaries.
- Redact credentials, personal information and unrelated private data before committing.
- Include updated session records in every commit.

Run `python3 experiments/archive.py` and `python3 -B experiments/verify.py`
before each commit. Review the export for sensitive data. See the
[session format and privacy boundaries](experiments/sessions/README.md).
If original records are unavailable, report the gap. Never reconstruct
missing history or publish private reasoning, hidden instructions or
unrelated sessions.

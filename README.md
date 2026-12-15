# TygoScript

> [!IMPORTANT]
> **TygoScript is an experiment in autonomous software engineering, not a production-ready programming language.**
>
> The language itself is not the primary objective. It is an experimental environment for investigating whether successive generations of frontier AI models can independently build, audit, verify, optimize and maintain a complex software system, ultimately progressing towards a self-hosting compiler with minimal human intervention.
>
> **A fundamental rule of the experiment: no human will ever write, modify or fix the project's source code directly.** All implementation, refactoring, testing and bug fixes must be performed by AI agents. Human intervention is restricted to prompting, defining objectives and evaluating results. This rule applies throughout the lifetime of the experiment, including external contributions.
>
> The experiment directly challenges Lauren Tan's suggestion that developers should move lower in the stack, towards framework and programming language development, to remain relevant. The hypothesis is that specialized engineering knowledge and architectural judgment are learnable capabilities rather than inherently human advantages.
>
> The initial working prototype was produced by GPT-6.3 Astra in approximately 16 minutes, following a human-defined language specification. Subsequent sessions have focused on autonomous verification, architectural audits and refinement. These results are preliminary, not proof of production readiness or complete autonomy. The implementation is incomplete and may contain bugs.
>
> The [original experiment prompt](docs/original-prompt.md) is preserved for transparency. See [experiments and measurements](docs/experiments.md) and [coverage and limitations](docs/status.md) for the recorded evidence and outstanding work.

Tygo is a statically typed native language for trusted programs. It emits AArch64 and x86-64 machine code directly on macOS and links the Go scheduler and tracing collector. The reference environment is Apple Silicon with Go 1.25.6, cgo, Apple Clang and the macOS SDK. The x86-64 target has been exercised through Rosetta. See [coverage and limitations](docs/status.md) for what has been verified.

## Background

I am a software developer, but I have no prior experience in programming language design or compiler engineering. I would not know how to build a compiler or runtime from scratch.

Lauren Tan argued that a tech-savvy doctor can use AI to build good applications, while developers should move lower in the stack towards framework and language development to remain relevant.

My counter-hypothesis is simple: **a tech-savvy doctor is to an application developer what I am to a compiler engineer.** If the former can use AI to build good applications without specialized software engineering expertise, why shouldn't the latter be able to build a good compiler without specialized compiler engineering expertise?

TygoScript is an attempt to test that hypothesis empirically, not to assume it is true. My role is to express what I want through prompts and evaluate the results. All implementation is delegated to AI.

## Run locally

```sh
./build
./tygo run examples/main.tg
export PATH="$PWD:$PATH"
cd examples
tygo check
tygo run main.tg
tygo test
tygo bench
tygo fmt
```

From the repository root, `./verify` runs the compiler tests, race detector, C embedding and dynamic linking tests, code inspection and short process benchmarks. Use `./verify --full` for repeated measurements, additional build configurations and translated x86-64 checks on Apple Silicon. This needs Git and Python 3 for fixtures and timing. For direct Go commands in the restricted workspace, first run `. ./env.sh`. The binaries built by `./build` and `./host/build` can be regenerated.

## Coroutines

```ts
function answer(out: Channel<i64>) {
  send(out, 42);
}

function main() {
  let out = channel<i64>(0);
  coro answer(out);
  print(recv(out));
}
```

`coro` launches a void function concurrently. The channel above has no buffer, so the sender waits for a receiver. The entry point joins all launched coroutines before execution completes. See [language reference](docs/language.md) for copy rules and synchronization.

## Packages

Run commands in the directory containing `tygo.toml`. Use `tygo lock` to validate the dependency graph and publish `tygo.lock`. Ordinary commands check the pins. The [examples](examples/tygo.toml) use a path dependency and a [file-local import](examples/imports.tg). Packages also support Git revisions, version requirements, feature flags and workspace members. See the [package and CLI guide](docs/packages.md).

Test and benchmark functions start with `test` and `bench`. Use `tygo test --filter Imports` to select tests, `tygo bench --warmup 8 --count 9` for repeated timings and `tygo fmt --check` to verify formatting without writing files.

## Developer guide

- [Research and development roadmap](roadmap.md)
- [Original experiment prompt](docs/original-prompt.md)
- [Language and runtime contracts](docs/language.md)
- [Compiler and runtime](docs/architecture.md)
- [Standard library](docs/library.md)
- [Native integration and C ABI](docs/embedding.md)
- [Packages and CLI](docs/packages.md)
- [Audit notebook](docs/audit/record.md)
- [Agent workflow and evidence preservation](AGENTS.md)
- [Experiments and measurements](docs/experiments.md)
- [Traceability and remaining work](docs/status.md)

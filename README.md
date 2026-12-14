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

Tygo is an experimental statically typed native language for trusted programs. This implementation targets **Apple Silicon macOS** with Go 1.25.6, cgo and Apple Clang. It generates AArch64 instructions directly. There is no source translation step. The runtime links the Go scheduler and collector. See [coverage and limitations](docs/status.md) before relying on it.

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

From the repository root, `./verify` also runs the compiler tests, race detector, C embedding and dynamic linking tests and process benchmarks. This needs Git and Python 3 for fixtures and timing. For direct Go commands in the restricted workspace, first run `. ./env.sh`. The binaries built by `./build` and `./host/build` can be regenerated.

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

Run commands in the directory containing `tygo.toml`. Without explicit files the CLI loads its top-level .tg files, enabled feature files and workspace members. Test and benchmark entry points start with `test` and `bench` respectively. The formatter rewrites indentation and trailing whitespace in place. It handles ordinary line-oriented code. Multiline comments and literals are outside its supported input.

```toml
[package]
name = "sandbox"
version = "0.1.0"
[dependencies.geometry]
path = "lib"
version = "1.0.0"
[features]
debug = "extra/debug.tg"
[workspace]
members = ["tools"]
```

Use `tygo lock` to resolve exact release versions and write a JSON `tygo.lock`. Replace path with a quoted `git` URL and optional quoted `rev` for Git. A normal build clones and checks out the pinned commit, then verifies content hashes. Local changes require a fresh lock. Enable comma-separated names via `TYGO_FEATURES`. The manifest parser supports this table and double-quoted string subset of TOML, one assignment per line, whole-line comments and single-line JSON-compatible member arrays. Workspace files share a module. See [the example import](examples/imports.tg).

## Developer guide

- [Research and development roadmap](roadmap.md)
- [Original experiment prompt](docs/original-prompt.md)
- [Language and runtime contracts](docs/language.md)
- [Compiler, runtime and C ABI](docs/architecture.md)
- [Experiments and measurements](docs/experiments.md)
- [Traceability and remaining work](docs/status.md)

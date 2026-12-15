# Packages and tools

Run `tygo` in the directory containing `tygo.toml`. Without a manifest the CLI reads the explicitly selected files or the current directory's `*.tg`. It does not search parent directories. The [examples](../examples/tygo.toml) form an executable package with a [local dependency](../examples/lib/tygo.toml).

## Commands

Put flags before filenames. Use `tygo --help` for the available options and `tygo --version` for the compiler version.

```sh
cd examples
../tygo lock
../tygo check
../tygo run main.tg
../tygo ir --optimized main.tg
../tygo test --filter '^testImports$' --count 3
../tygo bench --warmup 8 --count 9
../tygo fmt --check
```

- `check` parses, type checks, verifies and links. `run` invokes a parameterless main and joins its coroutines. An unhandled runtime fault or a returned Err makes the command fail.
- `ir` prints verified functions in name order. `--optimized` shows their transformed operations. Runtime services and native operations share this listing. Use [the code inspection tool](../audit/code.py) for actual instructions.
- `test` and `bench` discover top-level source functions whose names begin with the command name. Define concrete zero-argument entry points. `--filter` accepts a regular expression. A missing match, failed assertion, fault or returned Err fails the command. A test returning false also fails.
- `--count` selects timed repetitions. `bench --warmup N` performs N earlier untimed invocations. The printed median covers invocation and join within a loaded process. It may include first-use compilation, excludes program loading and cache publication, and prints the final benchmark value. Use the [process benchmarks](experiments.md) for whole-program costs.
- `fmt` validates syntax, rewrites whitespace, preserves tokens including comments and reparses the result. It checks all inputs before publishing individual files by rename. `--check` lists differences and exits unsuccessfully without changing files. Explicit files bypass package resolution for formatting.

## Manifest

Tygo accepts a strict subset of [TOML 1.0](https://toml.io/en/v1.0.0). Use package, dependencies, features and workspace tables, basic or literal single-line strings, booleans, string arrays and inline dependency tables. Duplicate and unknown keys fail. It does not implement all TOML values and table forms. This example illustrates the schema. Each source pattern and dependency must exist when enabled.

```toml
[package]
name = "sandbox"
version = "0.1.0"
sources = ["src/*.tg"]

[dependencies]
geometry = { path = "lib", version = "^1.0" }

[dependencies.tools]
git = "../tools"
version = ">=1.2.0, <2"
optional = true
default-features = false
features = ["reader"]

[features]
default = ["basic"]
basic = ["extra/basic.tg"]
debug = ["dep:tools", "tools/trace", "extra/debug.tg"]

[workspace]
members = ["viewer"]
```

A package needs a name and a full semantic version. Names start with an ASCII letter or underscore, followed by letters, digits, underscores or hyphens. The default source pattern is `*.tg`. Patterns are relative, use the host filepath glob syntax and select files in sorted order. Explicit CLI files replace the selected package's sources for that command. Dependencies still use their manifests.

Each dependency has the same name as its package and exactly one `path` or `git` source. A path is relative to the declaring package unless absolute. A Git source can be a local repository or a URL. An optional `rev` names a commit or reference. A repository must contain its Tygo manifest at its root. A path declared inside a checkout must resolve lexically inside it. Trust the sources, Git configuration and working directories. Do not put credentials in the manifest or Git URL.

Only exported declarations from direct dependencies are importable. Imports bind names in one source file. Declarations are visible throughout the package. Standard modules use names such as `std/string`. See [the language contract](language.md) and [the example import](../examples/imports.tg).

## Resolution and reproducibility

Tygo selects one version and source per package name. There is no registry. It evaluates transitive requirements and features together and backtracks over release candidates when constraints conflict. Incompatible sources or constraints, dependency cycles and tag/manifest mismatches fail resolution.

- Versions follow [SemVer](https://semver.org/spec/v2.0.0.html), with parsing and comparison from the [vendored Go module](../third_party/semver). Use `=1.2.3` for an exact release. A bare `1.2.3` is a caret requirement, allowing compatible releases below 2.0.0. `^0.2.3` stops before 0.3.0 and `^0.0.3` stays at that patch. `~1.2`, `1.*`, `1.2.*`, `*` and comma-separated comparisons are supported. A prerelease in a versioned requirement must be explicitly admitted at the same major, minor and patch.
- During resolution an explicit revision takes precedence. Otherwise a versioned Git dependency with release tags tries the highest compatible tag first. Tags can have a leading v. Unversioned requests or repositories without release tags use HEAD. All selected versions must satisfy the combined requests. This policy draws on [Cargo requirements](https://doc.rust-lang.org/cargo/reference/specifying-dependencies.html) and its [resolver](https://doc.rust-lang.org/cargo/reference/resolver.html). Tygo disallows simultaneous versions of one package.
- `tygo lock` resolves the workspace, validates the selected programs, then atomically replaces the JSON format 1 [tygo.lock](../examples/tygo.lock). Each external pin includes its source, version and a SHA-256 digest over the manifest and selected relative paths and file contents. Git pins include full revision IDs. Requested references, dependency names and enabled features are recorded when applicable. Workspace member files remain editable.
- Commands use locked resolution by default. A missing required pin, changed external content or stale entry fails. `--locked=false` explores new candidates without publishing a lock. Refresh with `tygo lock` after intentional changes, using the same feature flags as the subsequent command. Review and commit the lock with its manifest.
- `TYGO_HOME` selects a cache root for Git mirrors. By default Tygo tries the user cache under tygo, with temporary storage as a fallback. `--offline` requires all Git objects to be present. Each resolution checks out the selected revisions temporarily. This cache is separate from the [machine-code cache](architecture.md#persistent-compilation).

## Workspaces and features

A workspace can have a root package or just a `[workspace]` table with nonempty members. Each member directory with its own manifest is an independent package. For compatibility a directory without a manifest under a package root adds its `*.tg` files to the root package. Cross-member imports require dependencies.

With no explicit files, check, test, bench and fmt default to all members. Run and ir default to the primary package. Use `--package name` to select one or `--workspace` to select all. A virtual workspace with multiple members needs an explicit target for a single run. Resolution includes all members even when execution selects one.

Use `--features debug,viewer/extra` or set `TYGO_FEATURES`. An unqualified feature applies to the selected or primary member. A feature can enable another local feature, add a .tg pattern, activate an optional dependency via `dep:name` or request a dependency feature via `name/feature`. Enabled features are combined across requests. `--no-default-features` disables the implicit default on members. A dependency can independently set `default-features = false`. There is one lock for the selected graph. Different graphs may require different locks.

The integration tests use local Git repositories, file URLs, transitive version conflicts, untagged revisions and offline replay. External network transport is unverified.

# Roadmap

TygoScript is a longitudinal experiment in autonomous software engineering. The language and its ecosystem are the experimental environment, not the primary objective. The question is whether increasingly capable models can independently build, verify, optimize and maintain complex software with minimal human intervention.

## Experimental constraint

**A fundamental rule of the experiment: no human will ever write, modify or fix the project's source code directly.** All implementation, refactoring, testing and bug fixes must be performed by AI agents. Human intervention is restricted to prompting, defining objectives and evaluating results. This rule applies throughout the lifetime of the experiment, including external contributions.

This roadmap defines outcomes rather than prescribing implementation strategies. There are no fixed delivery dates. Milestones may overlap or change as the experiment produces new evidence.

## 1. Robust native language

- [ ] Complete the language specification and close the gaps in the [requirements traceability matrix](docs/status.md).
- [ ] Harden the frontend, type system, intermediate representation and native JIT through differential testing, fuzzing and independent audits.
- [ ] Complete the object model, generics, closures, pattern matching, adaptive numbers and error handling.
- [ ] Strengthen coroutine scheduling, synchronization, garbage collection and memory ownership.
- [ ] Expand native interoperability, the modular standard library and package management.
- [ ] Improve JIT optimization and persistent caching using reproducible, representative benchmarks.
- [ ] Extend native support beyond Apple Silicon to x86-64 and additional operating systems, particularly Linux and Windows.

**Evidence of completion:** independently reproduced correctness and performance results, documented semantics and a stable foundation for substantial programs.

## 2. Low-level parallelism (language milestone)

- [ ] Expose dedicated native OS threads alongside managed `coro` execution, with explicit thread creation, joining and lifecycle management.
- [ ] Support platform-specific CPU affinity and thread pinning, with clearly documented guarantees and limitations.
- [ ] Provide low-level synchronization, atomic operations, explicit memory alignment and hardware-aware parallel execution primitives.
- [ ] Support SIMD and vectorized computation where the target architecture permits.
- [ ] Define how dedicated threads interact with managed references, garbage collection and the coroutine scheduler.
- [ ] Verify correctness, scheduling overhead, CPU affinity, cache locality and multicore scaling with reproducible tests and benchmarks.

These are general-purpose language and runtime capabilities, independent of tgTorch or any other application. Managed coroutines remain the default abstraction. Dedicated threads provide additional control without implying execution outside an operating system.

## 3. Self-hosting

- [ ] Implement the compiler frontend in TygoScript.
- [ ] Progressively migrate type checking, IR construction, optimization and machine-code generation into TygoScript.
- [ ] Establish a reproducible bootstrap process using the original Go implementation.
- [ ] Demonstrate that the TygoScript compiler can compile itself and that successive compiler generations behave equivalently.
- [ ] Evaluate which runtime components can subsequently be migrated from Go.

Self-hosting the compiler does not require immediately replacing the Go scheduler, garbage collector or every native dependency. Runtime independence is a separate, longer-term objective.

## 4. Language tooling

- [ ] Build a language server written in TygoScript, sharing compiler frontend components where appropriate.
- [ ] Support diagnostics, completion, hover information, navigation and incremental analysis.
- [ ] Provide editor integration, initially for VS Code, and improve formatting, testing and package tooling.

**Evidence of completion:** a usable development environment for maintaining nontrivial TygoScript projects, including the compiler itself.

## 5. Native HTTP server

- [ ] Build a native HTTP server and reusable networking library predominantly in TygoScript.
- [ ] Exercise coroutines, sockets, routing, serialization, synchronization and graceful shutdown.
- [ ] Measure throughput, latency, memory consumption and sustained concurrency against suitable reference implementations.

## 6. Native GUI application

- [ ] Develop native GUI interoperability and reusable UI bindings or libraries.
- [ ] Build a nontrivial desktop application predominantly in TygoScript.
- [ ] Validate event loops, callbacks, thread affinity, rendering and native resource lifetimes.

## 7. FiveM integration

- [ ] Investigate CitizenFX's scripting runtime interfaces and the integration requirements for FXServer.
- [ ] Develop a TygoScript runtime adapter for server-side GTA V scripting, targeting supported native platforms.
- [ ] Implement a playable multiplayer server resource or small roleplay framework in TygoScript.
- [ ] Verify native API calls, event dispatch, coroutine scheduling and long-running server stability.

A custom FXServer build may be necessary. Compatibility with stock FiveM distributions is not assumed.

## 8. tgTorch

- [ ] Develop a native machine learning framework inspired by PyTorch, with the framework logic written predominantly in TygoScript rather than merely exposing LibTorch bindings.
- [ ] Implement tensors, automatic differentiation, neural network layers, optimizers and data loading.
- [ ] Use TygoScript's low-level parallelism primitives for hardware-aware CPU kernels where appropriate.
- [ ] Integrate established GPU and numerical libraries where appropriate.
- [ ] Validate tensor operations, gradients and training against PyTorch.
- [ ] Train a transformer using tgTorch.

Full PyTorch feature parity is a long-term research direction, not a prerequisite for the first useful tgTorch release.

## 9. Browser execution (exploratory)

- [ ] Investigate JavaScript or WebAssembly compilation and a lightweight browser loader.
- [ ] Preserve the coroutine syntax using cooperative suspension and browser event-loop scheduling, without requiring native multicore parallelism.
- [ ] Demonstrate a browser application written in TygoScript.

TygoScript remains native-first. Browser support is an optional execution target and must not dictate the native language architecture.

## Continuous experimental evaluation

Throughout every milestone, record:

- Model and execution configuration, inference consumption and wall-clock time.
- Human interventions and their purpose.
- Architectural decisions, failed approaches and subsequent corrections.
- Verified specification coverage, correctness failures and performance regressions.
- Independent audits, differential tests and reproducible benchmark results.
- Emergent self-orchestration, including model-created verification loops, decision records and other outer-harness behaviours.

Compare successive model generations wherever practical. Preserve prior baselines and distinguish reported results from independently reproduced evidence. Do not equate feature completion with correctness or production readiness.

The applications above are deliberately demanding real-world workloads. When one exposes a missing language capability, that gap becomes a concrete opportunity to improve the language and measure autonomous engineering progress.

See the [original experiment prompt](docs/original-prompt.md), [experimental record](docs/experiments.md) and [implementation status](docs/status.md) for the initial conditions and current evidence.

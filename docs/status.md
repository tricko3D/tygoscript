# Requirements traceability

Verified denotes a tested behavior on Darwin arm64. Partial denotes a working subset with listed gaps. Unverified denotes implemented paths without sufficient empirical coverage. Missing denotes absent behavior. The full language remains experimental.

| Requirement | Status | Evidence and scope |
| --- | --- | --- |
| Source frontend, typed IR, local inference | Verified | TestExamples, TestReject, examples/main.tg and compiler.go |
| Static safety, developer experience | Partial | Negative tests cover invalid types, returns, channels, options, numeric mixing and launch syntax. Generic bodies are deferred. Token diagnostics lack file positions. No soundness proof or fuzz campaign. |
| Structural types, inheritance and dynamic dispatch | Verified | testObjects, testFunctions and testLayout cover reordering, aliasing and overrides |
| Object model | Partial | Positional construction, class initialization hooks, public/private fields and methods work. Missing computed properties, protected members, interface methods and general constructor overloads. |
| Closures and first-class functions | Partial | Captured unary closures and named unary function values. No multi-parameter function values or mutable captured cells. |
| Fixed-width numbers | Partial | TestDifferential compares 8,000 arithmetic cases with Go across eight widths. Floating operations and explicit conversions have examples. Full IEEE edge cases and every conversion pair remain unverified. |
| Adaptive number | Partial | TestAdaptive checks integer overflow, subtraction underflow, mixed operands and loops across tiers. Guarded native specialization covers add and subtract. Other operations use runtime helpers. |
| Variants, absence and error propagation | Partial | testOptions and testUnion cover match guards, failure, fallback, optional fields and tagged unions. No nested patterns, implicit union injection, optional calls or niche optimization. |
| Specialized generics | Partial | identity instantiated for struct and string. Type-specific IR and native code, one type parameter, no constraints, shared reference bodies or public runtime reflection. |
| Contiguous unboxed arrays | Verified | TestLayout and testLayout cover numeric primitives and flat numeric structs. Nested managed elements unsupported. |
| Coroutine launch and M:N parallelism | Verified | TestCoroutineSyntax, testChannels, TestConcurrentGC and worker scaling measurements |
| Synchronization and select | Partial | Buffered and synchronous channels, receive selection between two channels, mutex and atomic add. No general select arms, cancellation, deadlock detection or channel close. |
| Concurrent tracing GC | Verified | Linked Go collector, forced collection with 500 blocked senders and repeated collection alongside 1,000 coroutines. No long-duration heap retention study. |
| Escape analysis and stack storage | Partial | TestLocalStruct checks scalar elimination. No general interprocedural escape analysis or native stack allocation of aggregates. |
| Machine code, tiering, persistent reuse | Verified | TestMachine, TestCache, TestAdaptive, BenchmarkTier, disassembly, warm process traces and timings. Cache integrity assumes trusted storage and manually versioned ABI. |
| Portability and advanced optimization | Missing | Additional architectures, inlining, devirtualization and general optimization passes |
| Native embedding and dynamic libraries | Partial | host/build exercises both directions. ABI limited to two integer arguments and integer returns. No managed handles for user objects, general FFI signatures or library unloading. |
| Core and optional standard library | Partial | testLibrary and minimal build. Basic file reads, string length, square root and JSON quoting. No full serialization, maps, file writes or per-module linking. |
| Imports, exports, packages and reproducibility | Partial | TestPackages and testImports validate exact versions, local and local-Git sources, pinning and drift. Restricted TOML, shared declaration namespace and limited function visibility. No version ranges or solver. |
| Workspace and feature inclusion | Partial | TestFeatureWorkspace verifies file selection. No independent member resolution. Remote Git transport unverified. |
| CLI and development workflow | Verified | run, check, test, bench, lock and line indentation with TestFormat. Formatting is limited to the documented source subset. |
| Robustness under failures | Unverified | Deadlocked peers can hang after another coroutine fails. Diagnostics, pathological recursion, malicious cache tampering and long-running native callbacks require more work. |

## Engineering assessment

The strongest evidence is for native numeric loops, synchronization and repeatable packaging on the development machine. The explicit frame split keeps managed ownership simple. Crossing into Go for every rich operation and retaining slots for a whole activation limit throughput and increase memory consumption. Benchmark coverage favors arithmetic. Results should not be extrapolated to games, object-heavy code or real-time scheduling.

The largest maintenance risks are handwritten instruction encodings, string-based types and opcodes, and coupled parsing and checking. Next priorities are typed IR verification, randomized control-flow differential tests, source spans, reliable cancellation after errors, lifetime analysis and broader object-heavy benchmarks. Package isolation and a richer host ABI should precede production embedding.

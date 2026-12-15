# TygoScript requirements traceability

These rows track the [original experiment](original-prompt.md) and the later change to `coro`. Each status applies only to the behavior named in its row. **Verified** means implemented and exercised by the listed evidence. **Partial** means the implementation covers a subset or a material restriction remains. **Unverified** identifies an implemented path without a representative run. **Missing** identifies work without an implementation. The experiment has no production-readiness or soundness certification.

The reference machine is an Apple M4 running macOS. arm64 results use hardware execution. darwin/amd64 results use Rosetta. The [pre-audit sources](audit/baseline.tar.gz), [original failures](audit/baseline-probes.txt), [audit notebook](audit/record.md) and [experimental record](experiments.md) separate previous claims from independently reproduced observations. Test names refer to Go tests unless a command or file is named.

## Frontend and language

| Requirement | Status | Evidence and limits |
| --- | --- | --- |
| TS-inspired grammar, source positions and immutable syntax | Verified | internal/syntax, TestParseExamples, TestTypeAdjacency, TestCompoundAtEndOfInput, TestGenericBodyImmutable and TestDiagnosticPosition. [Parser fuzz campaign](audit/fuzz-Parse.txt). |
| Static checking, local inference and rejection of invalid programs | Partial | TestReject, TestSemanticErrors, TestDeclarationErrors and [checker fuzz campaign](audit/fuzz-Check.txt). Inference is contextual and local. Some generic calls need explicit type arguments. No proof of soundness. |
| Structural interfaces, inheritance and override dispatch | Verified | TestNewFrontend, TestForwardRecords, TestGenericMethods and TestOptimizedIR. Public fields match by name and exact type. Method signatures are invariant. Classes and value structs retain nominal identity. |
| Value and reference semantics, constructors, properties, encapsulation | Verified | TestBaseConstruction, TestConstructorLoopPaths, TestConstructorRejections, TestValueReceivers, TestSharedValueIntegrity, TestValueDisplay. One constructor per record, explicit super arguments where needed and conservative restrictions on escaping this. |
| First-class functions and closures | Verified | TestClosureScopes, TestClosureInference, TestClosureErrors, TestHeapRoots and host/handles.c. Multi-argument functions, contextual arrow functions, generic function values and closure calls after collection. Captures are snapshots and shared references retain identity. |
| Import and export visibility | Verified | TestFileImports, TestModuleScopes, TestDependenciesAndFeatures and TestWorkspaceCLI. Imports are file-local and declarations are package-local. Only declared direct imports can expose another package's exports. |
| Signed and unsigned integer widths, overflow and conversion | Verified | TestDifferential, TestControlFlowDifferential, TestIntegerConversions and TestCheckedIntegerConversions. Modular integer casts, checked tryInt, signed minimum and zero divisors. |
| Binary32 and binary64 | Verified | TestNativeFloatDifferential, TestFloatingBranches, TestNumericLiterals, TestAdaptiveFloatSingleRounding. IEEE edge tests compare NaN categories. Payloads and nondefault host floating environments are outside the contract. |
| Adaptive number specialization and promotion | Verified | TestAdaptiveDifferential, TestExactMixedComparison, TestAdaptive, TestFloatingBranches. Exact integer overflow and division use arbitrary precision on slow paths. Native guarded paths are restricted to eligible frame sizes. |
| Result, Option, propagation and exhaustive patterns | Verified | TestPatternCoverage, TestCoverageDifferential, TestClosureInference, examples/composition.tg and examples/tests.tg. Nested patterns, guards, optional calls, fields, indexing and lazy fallback. |
| Tagged union types and type patterns | Verified | TestUnionAssignments, TestUnionRejections, TestPatternCoverage and examples/tests.tg. A unique compatible alternative is injected automatically. Ambiguous values need explicit Left or Right. Typed patterns narrow the selected alternative. |
| Non-nullable values and compact Option representation | Verified | TestReject, TestNestedLayout, TestJSONRepresentations and TestHeapRoots. Nil marks absence internally. Packed value arrays use an explicit presence byte. |
| Generic record, function, method and alias specialization | Verified | TestGenericImageSharing, TestGenericMethods, TestGenericMethodErrors, TestDependentConstraints, TestNumericConstraints and TestForwardRecords. Runtime names are retained. Matching reference shapes can share code and incompatible value shapes have distinct images. |
| Contiguous unboxed storage | Verified | TestNestedLayout, TestLayoutDAG, TestCollections, TestNativeArrayDifferential, TestNativeRowLayout, examples/vectors.tg and host/plugin.tg. Fixed-layout arrays and lists are packed. Managed elements use traced storage. |

## Compiler and runtime

| Requirement | Status | Evidence and limits |
| --- | --- | --- |
| Verified slot IR and source diagnostics | Verified | TestInvalidIR, TestLiveRoots, TestOperandLifetimes, TestRuntimeDiagnostics and `tygo ir --optimized`. Internal consistency checks run before emission. |
| Direct native JIT and tier promotion | Verified | TestMachine compares executable memory with emitted bytes. TestPromotionBudget, TestServiceLoopPromotion and TestCacheTierPromotion cover long-running first calls. audit/code.py verifies cold and warm digests for [sum](hot-sum.asm), [class, array and adaptive kernels](audit/kernels-arm64.asm) and [translated code](audit/kernels-x86-64.asm). No source translation or external VM. |
| Inlining, devirtualization and scalar optimization | Partial | TestOptimizedIR, TestTransitiveElimination, TestInlineContinuation, TestScalarReplacement, TestRecordReassignment, TestLocalAliases, TestReferenceNarrowing, TestNativeClassProjection, TestPreserveAllocations and [the packed simulation](audit/simulation.txt). Straight-line leaf inlining, constant propagation, local scalar replacement and native indexed array operations and projected class fields. General direct calls, loop range analysis and interprocedural escape analysis remain open. |
| Machine instructions and architecture portability | Partial | TestAssemblyMatchesClang and TestX86AssemblyMatchesClang compare bytes with Apple Clang. Darwin arm64 and translated x86-64 pass the execution suite. |
| Persistent machine code, profiles and invalidation | Verified | TestCacheBounds, TestConcurrentCacheCommit, TestReadOnlyCache, TestCompilerImageIdentity, TestCacheDependency, TestArenaPublication and [decoder fuzzing](audit/fuzz-DecodeBundle.txt). Source, dependency, build, target and instruction profile identity. Trusted local storage only. Startup benefit depends on workload. |
| Lightweight coroutines, shared heap and M:N scheduling | Verified | TestCoroutineSyntax, TestCoroutineStress, TestParkedCoroutineScale, TestSharedValueIntegrity, TestClassCommunication, TestConcurrentGC and [worker controls](audit/controlled.txt). Go provides the scheduler. Native sections have a fixed permit count. |
| Typed channels, select and close | Verified | TestChannelModel compares 100,000 operations with Go. TestMultiRegistration, TestWaitingSelection, TestChannelPrimitives and examples/coroutines.tg cover buffered, synchronous, default, duplicate and closed cases. |
| Mutex, atomics and coordination | Verified | TestConcurrentCollections, TestChannelPrimitives and host/handles.c. Synchronization is required for compound shared mutations. The scheduler uses a shared lock for communicating peers. |
| Fault cancellation, join and deadlock diagnosis | Partial | TestFaultPropagation, TestSharedScheduling, TestSharedCancellation and TestCancellationWithdrawsAllArms. Detects fully parked managed groups. External callbacks, external I/O stalls and active infinite loops can prevent progress. |
| Concurrent tracing GC, nonmoving heap and managed roots | Verified | TestHeapRoots uses weak pointers, TestConcurrentHeap uses runtime metrics, TestNativeArrayRoots and TestConcurrentGC exercise suspension and concurrent collection. Heap behavior comes from the linked Go runtime. Stacks can move. |
| Escape analysis and automatic stack allocation | Partial | TestLocalStruct, TestScalarReplacement, TestStackFrameBoundary. Small word frames use local arrays and selected allocations are eliminated. Managed aggregates generally remain heap objects. |
| Physical x86-64 hardware | Unverified | The translated test runs check instruction and ABI compatibility on this Apple Silicon host. |
| Linux and Windows native runtimes | Missing | The mapping, image identity, SDK linking and test harness currently depend on Darwin. |

## Embedding, libraries and tools

| Requirement | Status | Evidence and limits |
| --- | --- | --- |
| C ABI, dynamic library calls and native registration | Verified | TestNativeContracts, TestNativeDescriptorDepth, host/main.c and host/plugin.tg. Scalar values, C strings and nested by-value structs. libffi checks offsets and alignment. Variadic calls and arbitrary pointer graphs are outside this ABI. |
| Embeddable runtime, value exchange, lifetime and reentrancy | Verified | host/advanced.c and host/handles.c exercise calls through a separately linked dylib, handles, stale IDs, threads, unload checks, reentry and callbacks. Native code and host-supplied signatures are trusted. |
| Modular core and optional standard library | Verified | TestFiles, TestCollections, TestJSON, TestConcurrentCollections, examples/library.tg and minimal builds. Math, strings, filesystem, serialization, collections, time and synchronization are separately selectable. |
| TOML manifests | Partial | TestManifest, TestMalformedManifest and [manifest fuzz campaign](audit/fuzz-Manifest.txt). Strict package-schema subset of TOML. |
| SemVer, resolution, lockfiles, local and Git dependencies | Verified | TestVersion, TestBacktrackingAndOffline, TestLateGitConstraints, TestAmbiguousLock and TestTemporaryResolution. One version per package name. Git fixtures use local repositories, tags and revisions. |
| Network Git transport | Unverified | Only local Git and offline cache fixtures were available. |
| Workspaces, feature flags and member isolation | Verified | TestFeatureWorkspace, TestDependenciesAndFeatures and TestWorkspaceCLI. The selected graph and feature set determine the lock. |
| Unified CLI, testing, formatting and benchmarking | Verified | TestCLIExitStatus, TestFormatting, TestGenericSpacing, TestFormat, examples/tygo.toml and `./verify`. Formatting validates token preservation and reparses the output. |
| Research record, transcripts and audit reproducibility | Partial | [Audit notebook](audit/record.md), [session export](../experiments/sessions/README.md), experiments/test_archive.py and experiments/verify.py. Public events are retained through each snapshot cutoff with redactions. Complete historical inference telemetry is limited to the records available locally. |

See the [architecture assessment](architecture.md) for priorities. Low-level OS threads, a self-hosted compiler and applications in the [long-term roadmap](../roadmap.md) are separate research milestones.

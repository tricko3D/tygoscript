# Independent audit notebook — 2026-12-14 UTC

The original experiment brief and the later `coro` change are the acceptance criteria. The initial local language reference describes an implementation subset. A passing example alone does not establish a general requirement.

## 09:21 — Freeze and reproduce

Archived the original sources, driver, examples, reports and documentation before editing. The workspace had no Git metadata. The [archive](baseline.tar.gz) checksum is the first line of [the clean verification run](baseline.txt). Executed the archive in an empty temporary directory with separate Go and Tygo caches. Rebuilt with Go 1.25.6 and Apple Clang 17 on macOS 15.5 arm64. The old suite passed, including C examples and race tests. The race link still warned about LC_DYSYMTAB. The original measurements varied substantially when repeated, especially the single-worker control. The original script runs serial first, places warmup inside one timer and measures CPU across both sections.

[Independent disassembly](baseline-disassembly.txt) retrieved both cache tiers, checked SHA-256 against the filename and payload, decoded the resume table and wrapped the instruction words in a Mach-O object for otool. Tier 0 sum occupied 188 bytes and tier 1 occupied 384. The latter still spills two slots per iteration, includes redundant loads after return and branches through multiple exits. Native integer addition and loop branches are real. Cache hits were traced in a separate process. The binary shape gives no evidence that calls, record operations or synchronization execute within that native loop.

## 09:22–09:24 — Independent probes and measurements

[Black-box probes](baseline-probes.txt) failed 19 of 25 target expectations. These include changes to the specification as well as defects. In particular exact mixed comparison, an IEEE remainder policy, prefix precedence, generic definition checking and deadlock diagnosis strengthen or change the prior contract. Separately, a legal zero-slot function failed on promotion, generic parsing mutated shared tokens, invalid unlock terminated the process, and faults left peers blocked past a two-second deadline. Full reproducer inputs are in audit/probes.py. Each case uses a new process and cache.

[Controlled summary](baseline-controlled.txt) and [raw trials](baseline-controlled.csv) separate serial and parallel processes, alternate order, randomize worker counts, validate each result and report medians and median absolute deviations. CPU/wall reached 3.52 with four workers while the one-worker control was 1.00. Warm 80-function launch through exit was 12.597 ms versus 45.935 ms cold and 10.466 ms with unavailable storage. The cold comparison includes file creation. It cannot establish that reading cache files is faster than compiling small functions. The unavailable-storage case still attempts I/O and is an imperfect proxy for a disabled cache.

## 09:25–09:26 — Execution lifetime

Replaced global wait and deferred error delivery with a per-invocation group. Registering any waiting alternatives, matching a peer and updating the parked count share a critical section. A waiter is removed from every queue before notification. The group cancels on first fault and joins all children before native code may be unmapped. Go schedules coroutines, stores buffered values and delivers wakeups. The interpreter-level channel layer owns pending operations so a failed execution can interrupt them. Blocking on arbitrary host functions remains outside its control. Reviewed Go runtime/chan.go and runtime/select.go for buffer ordering, rendezvous and selection behavior. The single group mutex is a scalability risk for communications between unrelated channels.

Added stress, negative and model tests in scheduler_test.go. The focused race run passed twice. Corrected the zero-slot tier guard. Extended channel operations with explicit close, optional receive, nonblocking send/receive, multi-receive selection, mutex misuse checks and atomic load/store/swap/compare-exchange.

## 09:27–09:31 — Numeric contracts and parser

Canonicalized literal width before lowering, parsed hexadecimal integers independently of decimal exponents and checked f32 overflow directly. Negation now preserves floating-point signed zero and the signed integer minimum. Chose exact comparison for mixed number representations to avoid nontransitive equality beyond 53 significant bits. Adaptive integer remainder by zero now returns NaN consistently with floating remainder. Fixed-width integer division and remainder still fault on a zero divisor. Tests alternate the two tiers, exercise random IEEE bit patterns and use arbitrary-precision rational arithmetic as a reference. After numeric and scheduler changes six probes still failed. Implemented an independent source-located parser under internal/syntax and exercised the example corpus plus operator adjacency tests before connecting lowering.

## 09:32–09:38 — Name resolution and typed lowering

Connected immutable syntax nodes to a declaration pass, module-local name tables, generic substitution, constraint checking and lowering. Diagnostics include file, line and column. The generic checker now validates bodies against symbolic parameters even when not instantiated. Added nominal class construction with definite assignment for parameterized constructors, structural method contracts, properties, multi-argument function types, captured functions, nested patterns, short-circuit optional calls, loop control and send/receive/default selection. Interface, module and control-flow tests exercise the combinations in examples/composition.tg and examples/coroutines.tg.

The rebuilt binary passed all 25 process probes. A direct run of both new example files passed all four entry points, and both C examples returned 42. A separate TestNewFrontend runs each new test 40 times. These check the feature interactions exercised, not general type soundness. Assertion locations, malformed IR, and code generation still need independent validation.

## 09:39–09:47 — IR safety and native code

Introduced function verification on the path from lowering to execution. It rejects invalid opcodes, slot indices, incompatible operands, malformed calls, invalid branch destinations and uninitialized paths. Backward liveness across both edges of an optional fallback distinguishes initialized success from missing-value control flow. Live sets now let the runtime clear dead reference slots at native exits. The CLI exposes the lowered form through `tygo ir`.

Checked the installed Go cgo contract, applied noescape and nocallback to the synchronous leaf trampoline only, and ran GOEXPERIMENT=cgocheck2 tests. Escape diagnostics and Go objdump showed stack-backed word and root arrays up to 32 slots. Larger activations use dynamic storage. Negative IR tests rejected malformed programs before code installation.

Replaced handwritten displacement arithmetic with label fixups and checked encoding ranges. Compared instruction bytes to Apple Clang and Mach-O __text. The earlier conditional skip assumed a PC fit one MOVZ. A multiword PC would change that offset. Added a register assignment weighted toward loops, constant hoisting, fused compares and branches, native division and remainder, signed/unsigned conversions, IEEE comparisons and integer or double number paths with guarded fallback. Disassembled the generated sum again. The optimized loop uses direct register additions and falls back to memory at runtime exits. Its size fell from 384 to 124 bytes. This is a code size measurement, not itself timing evidence.

## 09:47–09:51 — Publication and cache lifetime

Replaced one profile and up to two files per function with a checksummed per-program bundle. The program identity covers ordered module sources, runtime, CPU instruction-set target, code schema and build settings. Each shape also has a digest of its lowered representation. A per-directory advisory lock, reread, merge and atomic rename protect concurrent writers. The reader validates lengths, duplicate keys, entry offsets, profile bounds and checksum. A trusted cache remains necessary. The first long native backedge now promotes to optimized code at an explicit resume site. Generic class and string identities share a compatible image while keeping separate type records. TestCacheTierPromotion, TestConcurrentCacheCommit, TestCacheBounds, TestCacheDependency and TestGenericImageSharing passed. TestMachine compares mapped executable bytes with the installed artifact.

An intermediate run of benchmarks/compare.py measured the 80-function case at 13.250 ms cold, 12.158 ms warm and 12.257 ms with storage unavailable. Consolidation lowered cold publication cost considerably. The difference between warm and unavailable storage was within run variation. No general warm startup advantage over disabling the cache was established.

## 09:52–10:01 — Layout and C interoperability

Expanded the fixed layout descriptor to nested structs, optional payloads and adaptive numbers. Number arrays have 16-byte elements. Managed arrays retain typed Go references and require an initializer for non-defaultable elements. Nested options distinguish Some(None) from None. Tests exercise array copies, nested field updates, signed fields and class identity.

Replaced the fixed two-integer C cast with prepared libffi calls. Inspected the local Darwin SDK's ffi.h, libffi.tbd and Go cgo documentation. The bridge checks every record size, alignment and member offset against ffi_get_struct_offsets. It cannot infer a dynamic symbol's actual C signature. The declaration is a trusted host contract. Loading is deferred to first call. Closing unloads owned library references and releases descriptors. Compilation snapshots registered signatures. The first host build failed to locate tygo.h through the generated header. Switched host examples to the public header and an @rpath install name, then checked otool -L.

Both normal and GOEXPERIMENT=cgocheck2 builds passed the separate C host. Eight pthreads issued 4,000 calls, with additional tests for reentrant entry, stale handles, failed calls, a busy unload and owned data after unload. Dynamic calls include tiny, homogeneous float and larger nested structs, stack arguments, signed narrow integers, void and borrowed strings. TestNativeContracts exercises invalid names and symbols, missing libraries, null strings, embedded NUL and unsupported record representations.

## 10:01–10:03 — Shared-memory integrity

Added TestSharedValueIntegrity, which deliberately overlaps field and element accesses. The prior race tests passed because they synchronized user accesses. The new input triggered Go race warnings in layout.go at store/load for both packed and managed arrays and runtime.go at field set/get. An unsynchronized interface value could tear across a GC boundary. Added per-array and per-class synchronization for each load or store. The test passed three consecutive race runs. Compound updates still require user synchronization. Replaced host Go value formatting with bounded language-aware formatting that handles cycles and private fields.

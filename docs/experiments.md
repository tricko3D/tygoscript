# Experimental record, 2026-12-14

## Decisions and revisions

1. Started with an empty workspace on Apple M4, Darwin arm64. Inspected local Go 1.25.6 sources runtime/proc.go, chan.go, sema.go and mgc.go, sync/mutex.go, sync/atomic/doc.go and doc/go_mem.html. The scheduler separates runnable work from OS threads, channels associate blocked senders and receivers, and the collector needs precise roots and barriered writes. Reused the linked Go runtime and standard library under the Go BSD license. The installation includes LICENSE and PATENTS. No runtime source was vendored. Apple system APIs provide executable mappings and library loading.
2. Chose a direct AArch64 emitter for this single target to keep compilation, relocation and register state inspectable. Checked floating instruction words against Apple Clang assembly and otool. The first hand-built IR test returned 42 at both tiers. The first source loop returned 4950 ten times.
3. Kept all managed references in Go. Blocking operations exit native sections. Added a bounded native worker pool and periodic backedge yields so CPU loops cannot monopolize native permits indefinitely. The user specified the spelling `coro` during implementation. Updated grammar, diagnostics, examples, tests and documentation while retaining scheduling behavior. No other intervention was needed.
4. The first fallback implementation resumed in the middle of native code without an entry point. The optional test produced an invalid continuation. Generated resume stubs now reload registers and branch to the join. The initial cache compared regenerated code with disk bytes. Replaced that approach with validated continuation tables and machine code loaded before emission. Added per-file checksums and profile persistence.
5. The first C host linked successfully but dyld could not find libtygo.dylib. The sample launch now supplies a process-local search path. Both a C callback and a separately compiled dynamic plugin returned 42. A build with the minimal tag ran the sum example.
6. Git fixture commits failed with exit status 128 until signing was disabled for the temporary fixture. Local Git history now advances after locking to test pinned checkout. Reserving primitive names also exposed benchmark names f32 and f64. Renamed generated functions to sample0 through sample79.
7. Extended structural compatibility from matching prefixes to lookup by field name. Added scalar replacement for nonescaping flat structs and aligned storage for numeric struct arrays. The layout regression checks offsets 0, 2 and 8 with stride 16. Added guarded integer paths for adaptive arithmetic and checked overflow and mixed operands on both tiers.
8. The final verification command completed. The macOS linker emitted an LC_DYSYMTAB warning while linking the Go race test. The race binary passed. This warning remains unexplained. Race instrumentation covers Go code and cannot establish the safety of generated instructions or external C.

## Measurements

See [raw verification output](verification.txt) and run `./verify` to reproduce. Timings are local observations subject to system load. The tier benchmark forces the same kernel at each tier, ten measurements of ten million loop iterations per tier. Tier 0 averaged 24.691 ms and tier 1 averaged 17.599 ms, a 28.7% time reduction. The cached optimized sum function grew from 188 to 384 bytes. TYGO_TRACE showed a cold tier 0 followed by tier 1 and then a direct tier 1 hit on the second process. [The disassembly](hot-sum.asm) comes from the cached sum payload decoded with otool.

The concurrency benchmark performs four sums of fifty million terms and returns 4,999,999,900,000,000 in each mode. benchmarks/run.py warms the cache, runs three processes per worker count, and reports the median process and its two internal timings.

| Native workers | Serial ms | Four coroutines ms | Whole-process user CPU / wall |
| --- | ---: | ---: | ---: |
| 1 | 359.20 | 348.13 | 1.00 |
| 2 | 358.79 | 176.21 | 1.31 |
| 4 | 358.53 | 88.76 | 1.57 |

User CPU exceeding wall time across a process that also runs the serial kernel demonstrates multicore execution. The four-worker parallel section was about 4.04 times as fast as its serial counterpart. This workload has little communication and does not predict application scaling.

Fifteen pairs of new processes per source measured launch through exit. The tiny sum program took a median 8.34 ms cold and 7.62 ms warm. A generated 80-function workload took 49.83 ms cold and 35.27 ms warm. Cold means a new Tygo cache directory. OS filesystem caches remained enabled. These timings include cache writes, parsing, execution and process teardown.

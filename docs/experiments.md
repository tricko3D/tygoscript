# TygoScript experimental record

The experiment asks how far AI agents can take the [original brief](original-prompt.md) under human direction. The [traceability matrix](status.md) separates verified behavior, partial implementations and gaps. The [audit notebook](audit/record.md) records individual failures, diagnoses, discarded approaches, measurements, dependencies and design changes. The [session records](../experiments/sessions/README.md) preserve available public exchanges and tool activity. No independent human review or production deployment is claimed.

## Chronology and interventions

- **2026-12-14, about 08:58–09:14 UTC.** The user set the language goals, names, file formats and CLI. While work was underway the user changed the launch keyword to `coro` and requested coroutine terminology. The first working prototype took approximately 16 minutes of wall time. It compiled integer loops, embedded in a C host and passed its initial tests. The original implementation, measurements and notes are in the [pre-audit archive](audit/baseline.tar.gz).
- **09:21 UTC.** The user requested an independent adversarial audit. The same agent began a fresh evaluation of the existing implementation with independent test inputs and measurement drivers. This limits the independence of the review. The [clean rebuild](audit/baseline.txt) passed. The [first external probes](audit/baseline-probes.txt) missed 19 of 25 target expectations, including stricter semantics introduced during the audit. Two faults hung, an invalid unlock terminated the process and an empty function failed on promotion. The user asked about the reasoning behind measuring warm startup separately from file creation and testing the C boundary.
- **Later on December 14.** The workspace acquired Git history, the user's background statement and roadmap. The user specified the Git trailer, corrected its address, requested a redacted session archive, prompted continuation, asked for a progress check and requested a handoff for future sessions. The resulting [agent guide](../AGENTS.md) records the project's operating rules and how to resume verification. Human direction and evaluation are part of the experiment.
- **December 14–15.** The compiler, runtime and tooling evolved through multiple measured revisions. Gaps in the record around 15:34–19:47, 20:05–20:27 and 20:39–07:15 UTC preclude treating elapsed wall time as active engineering time. The 16-minute observation covers only the first prototype.

## Design experiments

The implementation reuses the linked Go scheduler, tracing collector, write barriers and growing stacks. The installed Go sources for task scheduling, channels, select, semaphores, mutexes, atomics, garbage collection, cgo and the memory model informed this choice. Tygo tracks managed waits and cancellation explicitly. Leaving all waits to the host primitives initially let a failed child strand its parent. A group lock now orders matching and cancellation. Its cost under contention remains a limitation.

The first emitter produced AArch64 instructions directly. An optional fallback resumed in the middle of a native fragment without restoring registers. Explicit continuation entries fixed that. A cache that checked freshly regenerated code could not save emission work. Relocatable bundles now load machine bytes and resume tables before emission. Both Darwin emitters are checked against Apple Clang. The audit added typed IR verification, liveness at service boundaries and tests for roots across collections. It exposed incorrect scalar replacement on reassignment and a closure that retained an unrelated object. See [the compiler design](architecture.md) and [the failing reassignment cases](audit/before-alias.txt).

The first C example required a loader search path. Later tests exposed ownership loss when a C output overwrote a handle argument. A bad function signature at a native boundary can still terminate a process. The current [C contract](embedding.md) uses explicit lifetime checks, synchronous borrowing and system libffi. Go and its standard library supply scheduling, memory management, serialization primitives and I/O. [The vendored SemVer helper](../third_party/semver) carries its upstream license and patent terms. The [package guide](packages.md) specifies supported manifest syntax and resolution limits.

## Reproduce

Reference system for the following measurements was an Apple M4 running macOS 15.5, Go 1.25.6, Apple Clang 17 and Python 3.14.2. ARM64 measurements ran on hardware. The x86-64 experiments used Rosetta. The [verification output](verification.txt) records build configurations, host checks, warnings and test results. Run from the repository root in an otherwise idle session.

```sh
. ./env.sh
./build
./verify --full --skip-bench
results="$(mktemp -d)"
python3 -B benchmarks/run.py ./tygo --output "$results"
python3 -B benchmarks/pairs.py "$results"
python3 -B audit/code.py ./tygo examples/main.tg
python3 -B audit/code.py ./tygo --kernels
```

The [benchmark runner](../benchmarks/run.py) retains raw samples when given a directory. `./verify` provides shorter smoke checks. `./verify --full --output "$results"` includes the longer campaigns. Use a fresh results directory. Each driver validates program output. The [paired analysis](audit/pairs.txt) checks matching trials and results, reports the median of within-trial time ratios and counts wins. A ratio above one favors the second mode. Intervals use the 2.5th and 97.5th percentiles of 5,000 resampled medians. These are descriptive statistics for this machine. Sequential observations can be correlated. The OS filesystem cache, temperature and competing work are uncontrolled.

## Measurements from the audit

These campaigns span successive builds on December 15. The [notebook](audit/record.md) records the changes between runs. The [four sample sets](audit/pairs.txt) contain 1,270 timed processes. All times below are launch through exit medians in milliseconds. Ratios of separate medians can differ from paired medians.

### Parallel work

The original benchmark timed serial first and aggregated process CPU across both phases. [The controlled run](audit/controlled.csv) separates them, alternates order and varies the worker count. Each program computes four sums of 50 million terms. Every result must equal 4,999,999,900,000,000.

| Workers | Serial | Four coroutines | Parallel user CPU / wall | Paired serial / parallel | Faster pairs |
| --- | ---: | ---: | ---: | ---: | ---: |
| 1 | 299.529 | 294.802 | 0.98 | 1.015× | 4/8 |
| 2 | 274.485 | 126.366 | 1.85 | 2.014× | 8/8 |
| 4 | 299.567 | 80.334 | 2.99 | 3.553× | 8/8 |

The four-worker CPU ratio shows simultaneous execution across cores. This kernel has little communication. [The earlier baseline](audit/baseline-controlled.txt) also used more than one core. Other workloads show costs. For instance the channel case grew from 21.525 ms in the baseline to [40.884 ms](audit/controlled.txt) in the later campaign. Builds and measurement times differed, so these numbers alone cannot assign a cost to one runtime change.

### Cache and tiers

A fresh cache entails publication and disk writes. The [baseline 80-function case](audit/baseline-controlled.csv) took 45.935 ms cold, 12.597 ms warm and 10.466 ms with unavailable storage. The new bundle reduced cold work. In the [later small-program trials](audit/controlled.txt) warm beat cold in 13 of 24 pairs for one function and 16 of 24 for 80 functions. The bootstrap ranges included one. Unavailable storage still attempts I/O.

For a separate 59,276-byte program with 161 machine images, tracing confirmed 161 warm hits and no misses. [Twenty trials per mode](audit/tiering.csv) yielded 42.677 ms cold, 41.704 ms with storage disabled and 28.586 ms warm. Warm won 19 of 20 pairs against disabled storage, with a median ratio of 1.439×. This workload forces optimized images and still pays frontend costs.

[The same campaign](audit/tiering.txt) checked million-iteration loops in separate processes with four workers, storage disabled and randomized mode order.

| Workload | Tier 0 | Automatic | Tier 1 |
| --- | ---: | ---: | ---: |
| Scalar helper | 328.999 | 10.175 | 10.806 |
| Adaptive arithmetic | 465.646 | 12.645 | 11.907 |
| Primitive array | 176.222 | 12.837 | 13.167 |
| Local class alias | 14.988 | 12.740 | 12.627 |
| Class published through a channel | 701.380 | 9.706 | 9.879 |
| Single implementation at interface site | 11.205 | 8.739 | 8.409 |
| Alternating implementations | 873.162 | 595.290 | 598.984 |

Inlining and direct field operations can remove a runtime transition per iteration. Alternating dynamic calls remain expensive. Near-equal times for forced and automatic optimization do not establish which is faster. [Disassembly](hot-sum.asm) shows 184 bytes for the baseline sum and 116 optimized on arm64. [The other kernels](audit/kernels-arm64.asm) contain actual indexed accesses, class field stores and overflow branches. Compare the [translated target](audit/kernels-x86-64.asm). The driver binds bytes to the traced digest and checks reuse in a second process.

### Simulation and promotion

The [simulation](../examples/simulation/main.tg) updates 16,384 particles for 32 ticks. An independent Python reference gives 23,330,419,247. [A threshold sweep](audit/promotion.csv) compared six promotion budgets across five workloads. Reducing the initial budget from 65,535 to 256 helped adaptive arithmetic and packed rows but slowed a batch of medium integer loops. The compiler now distinguishes these cases.

[The row experiment](audit/simulation.csv) validated 108 runs. With four workers, automatic execution took 2,252.179 ms with row lowering disabled and 10.918 ms enabled. The disabled path materializes records and repeatedly crosses the runtime boundary. This comparison measures a particular compiler optimization. The enabled simulation took 10.555 ms with one worker and four workers won only three of nine pairs. Startup dominates the short optimized workload.

The [architecture assessment](architecture.md) explains why native calls, root tracking, memory effects and synchronization still constrain general performance. The race detector covers Go code. Host sanitizers check instrumented native code. Neither establishes the correctness of arbitrary generated instructions. The Darwin linker warning about LC_DYSYMTAB in race builds remains unresolved.

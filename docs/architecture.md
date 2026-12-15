# Compiler and runtime architecture

TygoScript compiles trusted programs to native code. Go hosts a compiler, a linked runtime and the native entry points. Tygo functions execute as machine-code fragments separated by runtime services. A cold program still parses, checks and links before loading any machine code.

## Assessment

The initial design could run integer kernels. Completing the broader experiment required substantial changes. The [baseline](audit/baseline.tar.gz) coupled syntax, typing and emission, used one machine target, kept managed frame roots until return, and relied on host blocking without an invocation-wide cancellation protocol. Its [failure probes](audit/baseline-probes.txt) include hangs, invalid source being accepted and a process failure. Extending that implementation one operation at a time would preserve those problems.

The current split supports additional verified operations, native backends and standard modules. The main remaining architectural cost is the boundary between native fragments and Go. A method call that cannot be inlined crosses it repeatedly. Heap objects, strings, protocol dispatch, slow numeric paths and blocking operations still require the runtime. Optimizing arbitrary managed programs will require a richer calling convention, a strategy for roots in native frames, safepoint and unwind metadata, and more precise alias and escape analysis. Direct calls between native functions would also need explicit stack growth and cancellation rules.

The codebase still places checking, runtime value handling, the C API and code generation in one Go package. Several layers switch on string opcodes and canonical type names. Changes can drift across layers even with IR verification. A useful next separation is a typed descriptor and operation package shared by the verifier, specializer and two emitters. A dedicated control-flow representation with explicit effect information would make loop analysis and memory optimizations easier to review. A self-hosting compiler remains a [research goal](../roadmap.md).

## Compilation

1. [Package resolution](packages.md) selects sources and dependencies. The parser in [internal/syntax](../internal/syntax) constructs a source-positioned tree. The formatter uses the same lexer and parser. Generic instantiations reuse the immutable syntax.
2. [Declaration checking](../declarations.go) registers names and resolves record dependencies. [Type operations](../types.go) include structural compatibility, canonical type arguments and specialization. Interface and unconstrained generic parameters use symbolic checks. [Numeric constraints](../constraints.go) are finite sets whose concrete bodies are checked at definition time. The compiler also builds concrete functions on demand and links compatible method specializations before code generation.
3. [Checking and lowering](../compiler.go) produce typed slots and operations. Lifting a closure adds explicit capture parameters. Match coverage uses a decision diagram over variant tags and booleans. Constructor checking tracks fields definitely initialized on each incoming control-flow path.
4. [IR verification](../ir.go) checks the frame, operand roles, types, targets, signatures and initialization of live inputs. It computes reachability and a backward fixed point of live slots. [Escape analysis](../escape.go) counts all definitions, including incoming parameters. A single assignment from a class to a wider reference can preserve the narrower static type. Field indices are remapped by name and type. Selected nonescaping records use scalar slots, including local aliases of the same class. Reassigned or escaping aliases keep their storage. Eligible packed row accesses are grouped. Rewrites are checked again. Both tiers use the resulting frame. Use `tygo ir` and `tygo ir --optimized` to compare them.
5. [Image linking](../images.go) gives each function a machine key. It includes the source family, shaped slot and result types, operation fields, access and specialization plans. Compatible reference instantiations can use one image and profile while retaining their concrete signatures. Value types retain distinct representations. The current program still supplies all runtime metadata.

## Native execution

[The backend](../backend.go) emits machine code directly via [target assemblers](../internal/machine). Darwin arm64 uses AArch64 instructions. Darwin amd64 uses integer and SSE2 instructions and saves the callee-saved registers it uses. Each assembler is tested against Apple Clang. A successful Rosetta run establishes translated execution on Apple Silicon. Physical Intel performance remains unmeasured.

- **Tier 0** uses word slots for arithmetic results. Integer arithmetic, branches, division, comparisons, casts and basic fixed-precision floating operations can execute directly. Baseline adaptive operations and indexed memory accesses use runtime services.
- **Tier 1** expands eligible short scalar callees, resolves methods with a unique target, propagates integer constants, prunes known branches, drops dead pure operations and ranks registers by loop-weighted use. It combines selected moves and compare/branch pairs. [Adaptive paths](../adaptive.go) guard integer tags, overflow and exceptional division. Slow exits preserve the input slots for exact runtime evaluation. Frames above 2,048 slots use runtime adaptive operations.
- The [native access plan](../memory_codegen.go) selects at most one memory receiver per function, weighting operations in loops more heavily. [Array code generation](../array_codegen.go) can borrow the selected array for one native step. Reads and writes require an unsigned bounds check against the live element count. A failed check exits for the normal diagnostic. Packed rows use verified field sizes, offsets and stride. The runtime keeps the buffer alive and holds a read or write lock for that step. A check on one access does not prove a later index is valid.
- For a class receiver, a bounded pointer-free buffer holds the selected integer, boolean and fixed-width floating fields. The runtime projects those fields under the object's read or write lock. Only the statically writable fields are committed on exit, including at a poll or before a faulting service. Fields outside the first 32 slots and managed fields take ordinary runtime paths. The same mechanism supports inlining simple statically resolved class methods. A reference aliased through another slot triggers a service boundary before the runtime acquires another lock.
- Automatic tiering uses a shared saturating persisted score and the current invocation count. The eighth call normally selects tier 1. A backward jump can trigger compilation during a first invocation. The default initial budget is 65,535 taken backedges, reduced to 256 when a reachable loop includes a planned inline call, native array operation or eligible adaptive operation or projected field. The budget counts across service exits and loops in an activation. Later polls use 65,535. The [threshold sweep](audit/promotion.txt) motivated the distinction. The budget is a scheduling and compilation heuristic.

[Native entry](../jit.go) takes a pointer to a word bank, remaining ticks, an optional borrowed pointer to pointer-free array bytes or projected field words and the element count. A second bank holds adaptive tags. A 64-bit return value packs the original operation index in its low half and remaining ticks in its high half. Branches are relative. A suspension spills live registers. Generated resume stubs restore the registers required at the continuation. Optimized operations track their original indices. No generated instruction embeds a Go object, process code address or plugin pointer.

The per-program arena packs immutable images at 128-byte boundaries in page-sized mappings. [Publication](../native.h) uses MAP_JIT, the platform thread write-protection API, instruction-cache invalidation and an atomic image pointer. A per-machine lock serializes emission. Unload waits for ownership checks and releases the mappings. See [the C API](embedding.md) for handles, native calls and shutdown.

## Scheduling and memory

A Tygo coroutine runs on the linked Go M:N scheduler. A process-wide semaphore bounds concurrent native steps to the initial GOMAXPROCS. The permit is returned before service execution, blocking or yielding. Native calls into arbitrary libraries can block operating-system threads. Compute-only code polls at backward jumps.

[The scheduler](../scheduler.go) accounts for runnable and parked coroutines in each invocation. Channels use a FIFO buffer and queues of waiting senders and receivers. Selecting registers one choice across several queues. A successful transfer withdraws every registration before waking the participant. A shared lock orders registration, matching, close and cancellation against deadlock detection. This lock is also a scalability limit for independent communication within a group. Host calls with managed handles can share a scheduling group across already active roots. Managed deadlock diagnosis cannot see external waits.

[The runtime](../runtime.go) stores references in traced Go slots. Native code sees only scalar words and borrowed pointer-free bytes. A small activation uses local banks for up to 32 slots. Larger banks are allocated dynamically. The runtime releases dead references at service boundaries and keeps message values, closure environments and host handles in traced storage. Heap tracing, write barriers and stack growth are supplied by the linked Go runtime. The current nonmoving heap and movable Go stacks are separate properties. The C boundary never keeps Go stack addresses between calls. [Layout](../layout.go) determines which values can use packed arrays and which require managed storage.

Per-operation locks preserve the integrity of shared values. A compound update still needs synchronization. Cancellation wakes managed waits, polls compute loops and joins every launched child before reporting failure. A stalled external operation can delay this indefinitely.

## Persistent compilation

[The cache](../cache.go) loads one bundle per source and configuration on first use. Its name includes the source and dependency digest, compiler and cache versions, target, fixed ISA baseline, relevant build tags and flags, Go runtime version, the loaded Mach-O image UUID, and compilation experiments. A missing image identity disables persistence. The two tiers have separate entries in each shape record, so forcing a tier need not discard the other image.

A SHA-256 checksum binds the encoded payload to its filename. The decoder validates the architecture header, lengths, scores, duplicate keys, entry offsets, alignment and trailing data. Loading checks the operation count. The bytes contain continuation tables and relocatable machine instructions. The source frontend is still required. On clean program close, writers take a file lock, merge the latest scores and images, write a temporary file and rename it. Unavailable storage falls back to in-memory execution. There is no eviction policy or guarantee that a power failure preserves the latest write.

**Trust the cache directory as executable code.** A checksum detects accidental corruption. A writer who can replace a bundle can also replace its checksum. There is no machine-code verifier or sandbox.

| Setting | Meaning |
| --- | --- |
| `TYGO_CACHE` | Trusted directory, `off` for no storage, otherwise the platform user cache under tygo. Sourcing env.sh sets a temporary directory unless overridden. |
| `TYGO_TRACE=1` | Print name, tier, byte count, hit status, machine key and code digest to stderr when an image is installed. |
| `TYGO_TIER=auto\|0\|1` | Choose automatic promotion or force a tier. |
| `TYGO_HOT_LOOP` | Experimental override from 1 through 65,535 for the automatic first backedge budget. |
| `TYGO_PACKED_ROWS=off` | Disable row scalarization for controlled comparisons. |
| `GOMAXPROCS` | Set the linked scheduler's initial worker limit and native permit count. |

## Development checks

A new operation needs a type rule, input and output slots, a verifier rule, runtime or native execution, a review of purity and liveness, a cache identity review and tests on both forced tiers and promotion. Include observable errors in differential tests. Use `./verify` and the [experimental record](experiments.md) for reproduction. Code and cache files from older runs may be incompatible. The [requirements matrix](status.md) separates verified paths from outstanding work.

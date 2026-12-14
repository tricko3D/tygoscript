# Compiler and runtime

## Pipeline

1. syntax.go tokenizes and registers declarations. The checker in compiler.go uses recursive descent with precedence climbing, lexical scopes and contextual literal typing. It emits typed slots and operations directly. functions.go lifts closures into declarations with explicit capture parameters. Generic bodies produce a function per concrete type argument.
2. The op IR has a destination, two inputs, an immediate, an argument vector and a symbolic name. Branch destinations are operation indices. escape.go rewrites a local struct construction followed by a single copy into scalar slots when subsequent uses are limited to field reads and writes. Slots belong to a managed frame. layout.go handles packed array storage.
3. jit.go emits little-endian AArch64 words and fixes relative branches. At tier 0 every arithmetic result goes through frame memory. On entry eight, tier 1 caches the first seven slots in x9 through x15. Fixed integer arithmetic, comparisons, branches, and basic floating arithmetic execute directly. Hot adaptive additions and subtractions check integer tags and signed overflow before committing. A guard failure takes the same runtime path as tier 0. Frames wider than 2048 slots use the slow adaptive path. See [disassembled code](hot-sum.asm).
4. native.h allocates MAP_JIT pages, switches thread write protection around copying, invalidates the instruction cache and enters through a C function pointer. The native ABI takes a pointer to scalar words in x0 and returns the index of the next runtime operation in x0. Code contains no process pointers. A generated continuation reloads registers after the operation.
5. runtime.go handles calls, allocation, polymorphism, division, variants, strings, channels and other runtime operations. This is a hybrid execution engine. Runtime-heavy programs spend substantial time crossing cgo and dispatching operations. The JIT has no direct function-to-function calls yet.

## Scheduling and memory

A Tygo coroutine uses the linked Go M:N scheduler. A semaphore limits simultaneous native sections to the initial GOMAXPROCS. A counter in x8 returns control after 65,535 loop backedges. The driver releases the permit before blocking, allocating or yielding. Native calls into arbitrary libraries can still block an OS thread.

Each activation keeps a pointer-free word array with a second bank of number tags, plus a Go reference slice. Only words cross the JIT boundary. The runtime keeps the references reachable, applies Go write barriers, and owns all object pointers. A native section cannot manufacture managed pointers. Concurrent tracing and nonmoving heap collection come from Go. Go stacks may grow and relocate. References can live until function return even after their last use. No custom stack maps are needed for this ABI. Unhandled faults in a coroutine are reported at join. A blocked peer can prevent joining.

## Cache

Set TYGO_CACHE to a trusted writable directory and TYGO_TRACE=1 for diagnostics. The default directory is the user cache directory under tygo. Keys hash the target, baseline instruction set and code generation schema, Go version, function name, slot types and complete lowered operations. Functions have separate dependencies because calls always resolve symbolically against the current checked program. Changing a callee cannot leave an embedded address or inlined body in the caller. There are no optional CPU instructions or CPU-specific tuning flags. Bump the schema when changing instruction selection, frame conventions or lowering contracts.

Each tier file stores a SHA-256 checksum bound to its filename, a little-endian entry count and pairs of operation index and byte offset followed by native bytes. Cache hits skip emission. A separate saturating byte records call count. Writes use temporary files and rename. Profiles can lose concurrent updates. Checksums detect accidental corruption. A malicious writer can replace executable code. Treat the cache as trusted. A read-only filesystem disables persistence. The frontend still runs on every invocation.

## C embedding

Run `./host/build` from the root to generate host/libtygo.h, host/libtygo.dylib and exercise both host/main.c and host/plugin.tg. The sample uses DYLD_LIBRARY_PATH for local loading.

- TygoNew returns an opaque handle. Use it serially. TygoDelete releases it exactly once after evaluation and all callbacks finish.
- TygoRegister copies a NUL-terminated name and borrows a function pointer with signature uint64_t(uint64_t,uint64_t). Keep the function and containing library loaded through the last evaluation. The language declaration uses two i64 parameters and an i64 result with identical bit patterns.
- TygoEval borrows a valid source C string and writable long long pointer for one synchronous call. It copies source, creates a fresh program and runs main(): i64. A null result means success. On failure it returns a malloc-allocated message which the caller frees. No managed pointers escape. Do not pass invalid handles or unwind across the ABI.
- A native declaration may instead supply a shared library path and symbol. These handles currently live until process exit. Trusted binaries and matching signatures are required.

The optional library registry is in std.go. Build with `go build -tags minimal -o tygo .` to omit the entire registry. Add an operation by defining its type contract and implementation there. New operators need a precedence, type rule, IR operation, native lowering or runtime service, schema review and tests on both tiers.

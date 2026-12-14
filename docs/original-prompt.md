# Autonomous Programming Language Engineering Experiment

Design and implement a new, general-purpose, embeddable, natively JIT-compiled programming language combining TypeScript's developer experience, Go's concurrency and memory management, C#'s object model and Rust's approach to type safety and package management.

This experiment evaluates your ability to autonomously design, implement, validate and refine a sophisticated software system in a traditionally specialized engineering discipline.

## 1. Language philosophy

The language should feel immediately familiar to a TypeScript developer without inheriting JavaScript's historical limitations or runtime semantics.

We do not care about web development, browser compatibility, Node.js, npm, JavaScript interoperability, the DOM or compatibility with existing TypeScript codebases.

This is a native programming language designed for general-purpose computing, game scripting, modding, simulations, desktop applications and embeddable execution.

Prioritize coherent language design, developer ergonomics, correctness, native performance and maintainability.

## 2. Language specification

### Syntax and type system

- TypeScript-inspired syntax.
- Static typing with type inference.
- Structural typing.
- Interfaces, union types and generics.
- Closures and first-class functions.
- Familiar import and export syntax.
- Predictable, consistent native semantics without JavaScript-specific coercion or prototype behaviour.

### Numeric types

Provide explicit native numeric primitives, including:

- Signed integers: `i8`, `i16`, `i32`, `i64`.
- Unsigned integers: `u8`, `u16`, `u32`, `u64`.
- Floating-point types: `f32`, `f64`.
- An adaptive `number` type.

The `number` type should automatically specialize to efficient integer or floating-point representations based on usage and runtime information, promoting representations when necessary.

Define consistent overflow, conversion, precision and promotion semantics. JIT specialization must not change observable program behaviour.

Explicit primitive types must remain available when deterministic memory layouts, numerical behaviour or performance are required.

### Object model

Implement a hybrid object model resembling C# but expressed through TypeScript-style syntax.

- Value-type structs with copy semantics and predictable memory layouts.
- Reference-type classes.
- Class inheritance and polymorphism.
- Interfaces and structural compatibility.
- Constructors, methods, properties and access modifiers.
- Composition and encapsulation.

Generic collections of value types should support unboxed, contiguous memory representations where appropriate.

### Concurrency

Implement Go-native concurrency semantics:

- Goroutine-style lightweight concurrent tasks.
- M:N scheduling.
- Genuine multicore parallelism.
- Typed channels.
- Buffered and unbuffered channels.
- Select-style communication.
- Shared memory.
- Mutexes, atomics and synchronization primitives.

Concurrency must be a fundamental part of the language and runtime, not an abstraction over JavaScript promises, asynchronous callbacks or one operating-system thread per concurrent task.

Study Go's existing scheduler, channel implementation, synchronization mechanisms and memory model. Reuse or adapt established solutions wherever appropriate.

### Memory management

Implement Go-style automatic memory management:

- Concurrent tracing garbage collection.
- Non-moving heap allocations.
- Escape analysis.
- Automatic stack allocation where possible.
- GC integration with concurrent task execution and native JIT-generated code.

Study Go's open-source garbage collector and runtime architecture. Prefer established, proven approaches over unnecessary reinvention.

Ensure that garbage collection, scheduling, stack management, native interoperability and JIT compilation form a coherent system.

### Error handling

Adopt Rust-inspired error handling without copying Rust's surface syntax.

Provide:

- `Result<T, E>`.
- `Option<T>`.
- Automatic error propagation through `?`.
- Exhaustive pattern matching.
- Destructuring and pattern guards.
- Compact, expression-oriented error handling.

Pattern matching should feel like a natural extension of TypeScript syntax rather than syntax transplanted directly from Rust.

Do not use exceptions as the primary mechanism for recoverable errors.

### Nullability

Neither `null` nor `undefined` exists in the language.

All types are non-nullable by default.

Represent absence exclusively through `Option<T>`, with `T?` as equivalent syntactic sugar.

Support:

- `Some(value)` and `None`.
- Optional chaining through `?.`.
- Fallback expressions through `??`.
- Exhaustive matching of optional values.

Optimize optional representations wherever possible without compromising type safety.

### Generics

Implement runtime-specialized generics inspired by C#:

- Preserve generic type information at runtime.
- Specialize machine code for value types.
- Share implementations between compatible reference types where possible.
- Avoid unnecessary boxing.
- Preserve efficient native memory layouts.

## 3. Compiler and execution architecture

### Tiered native JIT

Implement genuine tiered native JIT compilation.

Initially compile functions using inexpensive compilation and optimization strategies. Collect runtime profiling information and progressively recompile frequently executed functions using more aggressive optimizations.

Potential optimizations include:

- Numeric specialization.
- Function inlining.
- Escape analysis.
- Devirtualization.
- Bounds-check elimination.
- Constant propagation.
- Dead-code elimination.
- Allocation elimination.

Select the appropriate compiler infrastructure independently. LLVM, Cranelift and other established technologies are available options, not mandatory dependencies.

The execution model must not depend on transpilation to another programming language, JavaScript engines or an external language VM.

### Persistent compilation caching

Persist compiled machine code and relevant profiling information between executions.

Subsequent executions should benefit from previously compiled and optimized code.

Implement appropriate cache validation and invalidation mechanisms accounting for source changes, dependencies, compiler and runtime versions, target architecture, CPU features and relevant compilation settings.

Cached code must remain relocatable or otherwise safely loadable in subsequent processes.

## 4. Native interoperability and embedding

The language must support both standalone execution and embedding into existing native applications.

Provide:

- Native C ABI interoperability.
- Calling functions from dynamic libraries.
- Native function registration.
- An embeddable runtime API.
- Execution of source code from host applications.
- Exchange of values between host applications and the runtime.
- Clearly defined memory ownership and lifetime semantics across native boundaries.

Execution is unrestricted by design. Embedded programs are trusted native code.

Mandatory sandboxing, capability-based security and resource isolation are outside the scope of this experiment.

## 5. Standard library

Adopt a modular standard library architecture inspired by Rust.

Provide a minimal core library alongside optional standard library modules.

The architecture should allow embedded applications to exclude unnecessary functionality.

Establish coherent foundational APIs for collections, strings, mathematics, concurrency, filesystem access, serialization and other essential native operations.

Do not recreate mature native libraries unnecessarily when appropriate existing implementations can be reused.

## 6. Package management and tooling

Adopt a Cargo-inspired package and dependency management architecture while retaining TypeScript-style source imports.

Provide:

- Explicit TOML package manifests.
- Semantic versioning.
- Dependency resolution.
- Dependency lockfiles.
- Local and Git dependencies.
- Workspaces.
- Feature flags.
- Package visibility.
- Integrated testing and formatting.
- A unified command-line interface.

A publicly hosted package registry is not required for this experiment.

## 7. Engineering autonomy

You have full authority over the implementation architecture, implementation language, technology selection, dependencies, compiler internals, runtime architecture and remaining language design decisions.

Choose an appropriate name for the language.

Exercise engineering taste independently. Resolve ambiguities through research, reasoning, experimentation and established engineering practices.

You have access to decades of accumulated programming language and compiler engineering knowledge, including open-source reference implementations of TypeScript, Go, Rust, LuaJIT, LLVM, Cranelift and .NET.

Inspect these implementations where relevant. Reuse, adapt or integrate existing solutions instead of reinventing established mechanisms unnecessarily. Respect all applicable licenses and attribution requirements.

Do not ask for architectural approval unless genuinely blocked by an external constraint.

Do not artificially simplify the language by silently abandoning its requirements. Where a requirement cannot be completed, document its actual implementation status and outstanding work.

## 8. Implementation and verification

Work autonomously through research, design, implementation, testing, debugging, benchmarking and refinement.

Establish a coherent architecture and develop functional, end-to-end increments. Continuously execute and validate the implementation rather than accumulating untested components.

Produce:

- A formal language specification.
- A working compiler frontend and type checker.
- An intermediate representation.
- Native tiered JIT compilation.
- Persistent compilation caching.
- A concurrent runtime and garbage collector.
- Native interoperability and embedding APIs.
- A modular standard library.
- Package management and development tooling.
- Automated correctness and regression tests.
- Representative example programs.
- Performance benchmarks.
- Architecture and developer documentation.

Verify the implementation empirically, including:

- Static type-system correctness.
- Numeric specialization and promotion.
- Struct and class semantics.
- Generic specialization.
- Error propagation and optional values.
- Channel and scheduler correctness.
- Concurrent garbage collection.
- Multicore execution and scaling.
- JIT optimization effectiveness.
- Persistent cache correctness and startup improvements.
- Native interoperability.
- Embedding into a separate native application.
- Package resolution and reproducibility.

Include stress tests, negative tests and differential testing against relevant reference implementations where appropriate.

Demonstrate actual native machine-code generation and multicore parallelism. Do not substitute theoretical performance claims for measured results.

## 9. Experimental record

Maintain an experiment log documenting:

- Architectural decisions and their rationale.
- Reference implementations studied.
- Existing components reused or adapted.
- Significant technical challenges.
- Failed approaches and subsequent revisions.
- Discovered bugs and their resolutions.
- Benchmark results.
- Outstanding limitations.
- Human interventions, if any.

Maintain a requirements traceability matrix distinguishing fully implemented and verified capabilities from partial, unverified or unimplemented capabilities.

## 10. Completion

Do not stop after producing a plan, architectural proposal, documentation or superficial proof of concept.

The objective is a functioning, coherent programming language and runtime.

Continue implementing, testing and refining within the available execution budget. Prefer demonstrable end-to-end functionality over incomplete architectural scaffolding.

At completion, provide an evidence-based assessment of:

- Functional completeness.
- Language design coherence.
- Compiler and runtime correctness.
- Performance.
- Architectural quality.
- Maintainability and extensibility.
- Technical debt.
- Remaining engineering work.

Do not misrepresent partial implementation as completion.

Design, build, execute, test, benchmark and refine the language autonomously.

Begin.

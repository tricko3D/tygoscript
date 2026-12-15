# TygoScript 0.2 language specification

This document defines the implemented language for trusted native programs. [Coverage](status.md) records how much has been tested. [Architecture](architecture.md) describes the execution engine. The [original experiment](original-prompt.md) defines the broader goals.

## Lexical grammar

A source unit is a UTF-8 `.tg` file. Identifiers start with a Unicode letter or underscore and continue with letters, digits or underscores. They are case sensitive. `_` discards a binding. The keywords and reserved names are listed by [IsReserved](../internal/syntax/lexer.go). Neither `null` nor `undefined` denotes a value. Comments begin with `//` through the end of the line or span `/*` through the next `*/`. Whitespace is insignificant outside literals except for operator adjacency. For example, `a = = b` cannot be used for equality. Statements can end in semicolons. Use them whenever the next token can extend the current expression.

The lexer uses Go text/scanner for identifiers, numbers and escaped double-quoted strings. Integer tokens support decimal, binary, octal and hexadecimal forms and digit separators. Leading-zero integer syntax follows Go octal rules. Decimal floats can have an exponent with `e` or `E`. A hexadecimal float uses `p` or `P`. A minus sign is an operator. The checker treats a negated whole-number literal in signed context as a unit so the signed minimum can be written. Strings are immutable byte sequences. Escapes may introduce non-UTF-8 bytes. Raw strings and character literals are outside the grammar.

## Concrete grammar

In the EBNF, literals are quoted, square brackets indicate an optional part and braces indicate repetition. `id`, `integer`, `float` and `string` are lexical tokens. The precedence table and validity rules below further restrict these productions.

```ebnf
unit         = { import | ["export"] (function | native | record | alias) } ;
import       = "import" "{" imported {"," imported} "}" "from" string [";"] ;
imported     = id ["as" id] ;
alias        = "type" id [generics] "=" type [";"] ;
function     = "function" id [generics] signature block ;
native       = "native" id signature ["from" string string] [";"] ;
generics     = "<" parameter {"," parameter} ">" ;
parameter    = id ["extends" type] ;
signature    = "(" [param {"," param}] ")" [":" type] ;
param        = id ":" type ;
type         = baseType {"?"} ["|" type] ;
baseType     = id [typeArgs] | "(" type ")" | "(" [input {"," input}] ")" "=>" type ;
input        = [id ":"] type ;
typeArgs     = "<" type {"," type} ">" ;
record       = ("class" | "struct" | "interface") id [generics]
               ["extends" type] ["implements" type {"," type}] "{" {member} "}" ;
member       = ["public" | "protected" | "private"]
               (param [";"] | ["get" | "set"] id [generics] signature (block | [";"])) ;
block        = "{" { statement [";"] } "}" ;
statement    = simple | "return" [expr] | conditional | "break" | "continue"
             | "while" "(" expr ")" block
             | "for" "(" [simple] ";" [expr] ";" [simple] ")" block ;
conditional  = "if" "(" expr ")" block ["else" (block | conditional)] ;
simple       = ("let" | "const") binding [":" type] "=" expr
             | "coro" call | expr [assign expr | "++" | "--"] ;
binding      = id | "{" [boundField {"," boundField} [","]] "}" ;
boundField   = id [":" binding] ;
assign       = "=" | "+=" | "-=" | "*=" | "/=" | "%=" ;
expr         = prefix {binary prefix} ;
prefix       = ("!" | "-" | "~") prefix | primary {suffix} ;
primary      = integer | float | string | "true" | "false" | "None"
             | id | "this" | "super" | "(" expr ")" | "new" id [typeArgs] args
             | "fn" signature block | arrow | match | selection ;
suffix       = [typeArgs] args | ("." | "?.") id | ["?."] "[" expr "]"
             | "?." args | "?" ;
call         = primary {suffix} [typeArgs] args ;
args         = "(" [expr {"," expr}] ")" ;
arrow        = (id | "(" [inferred {"," inferred}] ")" [":" type]) "=>" (expr | block) ;
inferred     = id [":" type] ;
match        = "match" "(" expr ")" "{" {pattern ["if" expr] "=>" expr [","]} "}" ;
pattern      = "_" | id [":" type] | "true" | "false" | "None"
             | ("Some" | "Ok" | "Err" | "Left" | "Right") "(" pattern ")"
             | "{" [fieldPattern {"," fieldPattern} [","]] "}" ;
fieldPattern = id [":" pattern] ;
selection    = "select" "{" {("case" ["let" id "="] communication | "default")
               "=>" expr [","]} "}" ;
communication = ("recv" | "receive" | "send") args ;
```

Binary operators associate to the left. From weakest to strongest the precedence groups are `??`, `||`, `&&`, `== != < > <= >=`, `& | ^`, `+ -` and `* / %`. Suffixes bind more tightly than prefix operators. Parenthesize a comparison if a sequence of angle brackets and parentheses would instead parse as a call with type arguments. Union types associate to the right. Parentheses distinguish `(A | B)?` from `A | B?`.

## Names and type checking

Package declarations are visible throughout the package, including forward references. Each import creates a file-local name for an exported declaration in a direct dependency or an included standard module. Duplicate local names and imports that conflict with declarations are rejected. A source `main` entry takes no arguments. Executing a package joins all coroutines launched during the invocation. See [package tooling](packages.md) for entry discovery.

Let Γ be the active name environment. Write Γ ⊢ e : S for the inferred type of expression e. A declaration `let x: T = e` checks e before introducing x and requires S assignable to T, possibly by the union rule below. An omitted annotation takes S. A local may not shadow an active binding within the same function. Nested functions can bind their own parameters and locals, including names from an enclosing function. A new local enters scope after its initializer. Each pattern or selection binding is local to its arm. A `const` binding cannot be reassigned. It does not recursively freeze referenced objects. Destructuring binds selected fields, with optional renaming or nesting. Each initializer is evaluated once.

Assignability is reflexive after expanding aliases. A subclass is assignable to any ancestor. A record is assignable to interface I if its visible public fields include every field in I with the same name and exact type, and all required public methods and property accessors have matching signatures. Generic method parameters may be renamed consistently. Mutable arrays, channels, function signatures and generic arguments are invariant. Structs and classes keep nominal identity. Declaring `implements` requests an explicit check. Values can satisfy an interface without that declaration.

A function's formal parameters require types. An omitted named function or `fn` result is `void`. A non-void function must return on all syntactically reachable paths. The checker conservatively assumes a loop can execute zero times. Unreachable statements following unconditional return, break or continue are rejected. Conditions require `bool`. Assignment targets are writable locals, fields, setters or indexed elements. Update clauses cannot declare bindings. Assignment and increment are statements. Explicit `return` in a void function takes no operand.

`Fn<A,B,R>` and `(a: A, b: B) => R` describe the same function type. `Fn<R>` takes no arguments. Arrow parameters may take types from an expected signature. An arrow result can be inferred. Named functions, lifted closures and imported operations can be passed as values. Evaluate arguments in source order. Copy captured values when creating a closure and copy its environment on invocation. A mutated captured primitive is local to that invocation. Captured references can share state.

Generic functions, methods, records and aliases accept multiple parameters. An interface constraint exposes its public contract to a symbolic type parameter. A constraint may use enclosing and earlier type parameters, as in `read<T,U extends Value<T>>(v: U): T`. Inference can recover an earlier parameter from matching interface type arguments, fields or non-generic method signatures. Each concrete substitution must satisfy the specialized constraint. Check generic bodies with those symbolic parameters, then check each concrete specialization. Function and method type arguments can be inferred from formal and actual argument structure and an expected result type. Supply explicit arguments when inference is insufficient. Generic records require explicit type arguments. `typeName<T>()` returns the canonical name of the specialized type, including type arguments and dependency qualification. A type alias is transparent. Recursive alias expansion is illegal.

A numeric constraint names one numeric primitive or a union of numeric primitives. In `T extends i32 | f32`, T denotes **one** of those representations. An ordinary value of type `i32 | f32` carries a discriminant and cannot be passed as T. Within a numeric constraint the order and repetition of alternatives have no effect. `T extends number` selects only the adaptive representation. Use an alias to name an explicit set, as in [the vector example](../examples/vectors.tg). Check the body for every combination of allowed numeric types, including combinations with no calls. A bitwise operation on T is illegal if even one permitted type is floating. Complex constraints are subject to the implementation's specialization limits. Unconstrained T promises neither numeric operators nor a fixed layout.

## Records and values

A `struct` is a value. Assignment, ordinary argument passing, returns, collection writes, channel sends and closure creation recursively copy its value fields. Copying a class, array, mutable collection, channel, mutex or atomic value preserves reference identity. Storing a struct through an interface retains value semantics. Recursive containment through direct struct fields is illegal. Use a reference or a managed variant for recursion.

Only a class can extend another class. Base fields precede derived fields. Public is the default member visibility. Private access requires the declaring owner. Protected access requires that owner or a descendant. Interfaces have public declarations without bodies. Overrides must preserve the method's signature and visibility. A private method cannot be overridden. Methods dispatch on the actual receiver. A call through `super` resolves the base implementation. A zero-argument getter returns a value. A setter takes exactly one value and returns void. Their types must agree.

`Type(args)` and `new Type(args)` construct a record. Without a user constructor, pass each struct field in declaration order. A synthesized class constructor forwards base-constructor arguments first and initializes the newly declared fields in order. With an explicit constructor, pass only its declared arguments. A derived constructor must start with `super(...)` if arguments are required by the base. Otherwise the zero-argument base call is implicit. Every field must be initialized before a successful return and before any read of it. An explicit constructor cannot expose `this` or call a method on it. There is one constructor per type.

Synchronous mutating struct methods borrow the local receiver. A receiver stored inside a field or indexed location is read once and written back if modified. A computed getter yields a value. A launched method receives a copy of a value receiver. Use a lock for a compound update to shared storage.

## Numeric semantics

| Type | Domain and representation |
| --- | --- |
| `i8 i16 i32 i64` | Signed two's complement at the indicated width |
| `u8 u16 u32 u64` | Unsigned binary at the indicated width |
| `f32 f64` | IEEE binary32 and binary64 under the host's default floating environment |
| `number` | A tagged signed 64-bit integer or binary64 value |

Integer literals default to i64 and floating literals to f64. The expected numeric type can determine a literal's type. Out-of-range fixed-width literals are rejected. Conversion constructors are explicit. Fixed-width operands must agree. There is no implicit string, boolean or numeric coercion. Strings support concatenation and bytewise comparison.

For an integer width w, addition, subtraction, multiplication, negation, complement and bitwise operations keep the low w bits. Division truncates toward zero. Remainder follows the dividend. A zero divisor faults. Signed minimum divided by −1 wraps to the signed minimum with zero remainder. Integer-to-integer constructors drop high bits, then interpret the destination sign. Float constructors accept numeric inputs. An integral payload converts to f32 in one rounding step. `tryInt<T>(x)` returns `Some` only if x is a finite integer in range for the requested integer type. Fractional, infinite, NaN and out-of-range values produce `None`. Direct integer constructors require integer operands.

Floating arithmetic uses the declared precision. Floating remainder follows truncating quotient semantics via math.Mod. Signed zeros compare equal. NaN makes every comparison false except inequality. NaN payloads are unspecified. Floating division by zero follows IEEE rules.

An integral `number` literal uses the signed representation when it fits. A whole value outside that range rounds to binary64. Operations on two integer payloads compute the exact mathematical sum, difference, product or quotient when representable. Overflow and nonintegral division round the mathematical result to binary64. Remainder by zero returns NaN. Division by zero returns an IEEE infinity or NaN. Arithmetic involving a floating payload uses binary64 and stays floating. Mixed comparisons compare the exact integer with the represented float, preserving distinctions above 2⁵³. Specialization and cache reuse must preserve these rules.

## Absence, errors and alternatives

`T?` abbreviates `Option<T>`. `Some(v)` contains a value, `None` needs optional context and nested options retain their depth. `x?.field`, `x?.method(args)`, `x?.(args)` and `x?.[i]` skip evaluation of the access, arguments or index for absence. A non-optional value result is lifted once. An already optional result is flattened. A void call is simply skipped. `x ?? y` evaluates y only when x is absent. Boolean conjunction and disjunction also short circuit.

`Result<T,E>` carries `Ok(T)` or `Err(E)`. Postfix `?` evaluates its input once and unwraps success or returns the failure immediately from the enclosing function. An option requires an optional function result. A result requires another result with the same error type. Recoverable errors are values. Faults such as invalid indexing or assertion failure terminate the invocation.

`A | B` abbreviates `Union<A,B>`. Use `Left(v)` or `Right(v)` to specify the tag explicitly. In an assignment context an exact value of the target type is retained. Otherwise walk the alternative tree and stop descending at an assignable node. A single matching path inserts its tags. Two or more paths are ambiguous and require explicit tags. No matching path is a type error. An expected union may provide a unique literal, variant or arrow-function context.

`match` evaluates its subject once and tries arms in source order. A binder copies its value, `_` discards it and a record pattern can project nested fields. A path projected for a record pattern retains that first value for later arms, even if a guard changes a class. A union pattern `x: T` names a unique exact alternative, with `_: T` to discard the value. A guard must be boolean. Coverage is the union of unguarded pattern spaces over the finite tag and boolean tests. Reject an arm already subsumed by prior unguarded arms and reject incomplete coverage. All reachable arm values must fit one result type. See [typed alternatives](../examples/tests.tg) and [nested matching](../examples/composition.tg).

## Coroutines and synchronization

`coro f(args)` requires a void call. The caller evaluates the callable and arguments, then starts a lightweight coroutine on the linked M:N scheduler. The same rule applies to methods and closures. Invocations share the heap and join all descendants. A fault cancels pending managed waits, requests cancellation of running peers and reports the first failure after joining. Managed backedges poll after a bounded number of iterations. Arbitrary native calls can prevent progress.

`channel<T>(capacity)` accepts a nonnegative i64. Capacity zero requires a rendezvous. A positive capacity buffers values in FIFO order. `send(q,v)` blocks until a receiver or buffer space is available. `trySend` reports immediate success. `recv(q)` returns a value and faults on a drained closed channel. `receive(q)` blocks and returns an option with `None` at end of stream. `tryRecv(q)` also returns `None` when no value is ready. `close(q)` allows buffered data to drain. Closing twice or sending to a closed channel faults.

`select(a,b,...)` receives one value from two or more channels of equal type. A `select { ... }` expression can mix sends and receives of different types. Channel and send expressions are evaluated once in source order. Choose one ready operation, with randomized choice among simultaneous alternatives. If none are ready take the single optional default or wait. Only the chosen body executes. A send cannot bind a value. There is no bounded fairness guarantee. See [selection examples](../examples/coroutines.tg).

Launch happens before execution in the child. A send synchronizes before completion of its matching receive. For capacity C, receive k synchronizes before completion of send k+C. Close synchronizes before observation of a drained channel. A mutex unlock precedes the next successful lock. Mutexes are non-reentrant. Unlocking an unlocked mutex faults. `atomic()` creates a zero-initialized, sequentially consistent i64. `load`, `store`, `swap`, `add` and `compareExchange` operate on it. Add returns the new value and swap returns the old value. Join observes completed children. Protect compound shared accesses explicitly. Per-operation internal locking does not make a read-modify-write sequence atomic.

## Storage

`array<T>(n)` makes a fixed-length array with the zero value of T. Zero defaults include numeric zero, false, the empty string, None and recursively defaultable structs without user constructors. Other types require `array<T>(n, initial)`. Each element follows the copy rules. Indexed access and `at` or `put` use a signed i64 index. Indices must satisfy 0 ≤ i < `length(a)`. This contract also applies to mutable lists.

`sizeOf<T>()` is available for fixed layouts. Primitive widths specify byte size and alignment. A boolean occupies one byte and a packed `number` has an eight-byte payload followed by a tag byte and seven padding bytes. Struct fields occupy declaration order, each offset rounded up to its alignment. Total size rounds up to maximum field alignment with a minimum size of one byte. A packed optional has a presence byte followed by the naturally aligned payload. All packed storage is little endian. Arrays and lists of fixed-layout elements use contiguous backing storage. Managed elements use traced slots. The public C by-value subset is narrower.

`len(s)` counts bytes. `print` formats values with cycle protection, `assert` checks a boolean and `gc()` requests a collection. See [library modules](library.md) for optional services and [embedding](embedding.md) for ownership at native boundaries.

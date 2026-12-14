# TygoScript 0.1 implemented language

## Grammar

This EBNF specifies the supported core. Braces outside quotes mean repetition. Brackets mean an optional production. Identifiers start with an ASCII letter or underscore. Use double-quoted escaped strings, decimal literals and line comments. The lexer uses Go text/scanner. A semicolon may terminate a statement or field. Use semicolons when the next token could extend the expression.

```ebnf
unit      = { import | ["export"] (function | record | native) } ;
import    = "import" "{" id {"," id} "}" "from" string [";"] ;
function  = "function" id ["<" id ">"] signature block ;
native    = "native" id signature ["from" string string] [";"] ;
signature = "(" [param {"," param}] ")" [":" type] ;
param     = id ":" type ;
type      = id ["<" type {"," type} ">"] ["?"] ["|" type] ;
record    = ("struct" | "interface" | "class") id ["extends" id]
            "{" { ["public" | "private"] (param [";"] | id signature block) } "}" ;
block     = "{" { statement [";"] } "}" ;
statement = "let" id [":" type] "=" expr | id ["." id] "=" expr
          | "return" [expr] | "if" "(" expr ")" block ["else" block]
          | "while" "(" expr ")" block | "coro" id arguments | expr ;
arguments = "(" [expr {"," expr}] ")" ;
expr      = primary { "." id [arguments] | "?." id | "?" | binary expr } ;
primary   = literal | id | ["new"] id ["<" type ">"] arguments | "(" expr ")"
          | ("-" | "!") primary | "fn" signature block
          | "match" "(" expr ")" "{" arm { [","] arm } [","] "}" ;
arm       = id ["(" id ")"] ["if" expr] "=>" expr ;
```

Binary precedence from low to high is `??`, `||`, `&&`, comparisons (== != < <= > >=), bitwise (& | ^), additive (+ -), multiplicative (* / %). Binary operators associate left. Fallback and boolean operators short circuit. Parenthesize field accesses under unary operators. Conditions require bool. There is no truthiness, implicit conversion, null or undefined.

## Static and dynamic semantics

A declaration binds a fresh local in its block after evaluating the initializer. Shadowing an active local is disallowed. If its type is absent use the initializer type. Parameters require annotations. Omitted function results mean void. A nonvoid function must return on all syntactically reachable paths. The checker conservatively treats loops as possibly empty. Generic functions accept one type parameter, inferred from a direct parameter occurrence or passed explicitly. Bodies are checked for each requested specialization.

A value of S can be assigned to T when S equals T, S derives from T, or T is an interface and S exposes every required field with the same name and exact type. Field order is immaterial. Construct structs and classes with all fields in declaration order, base first. Classes may run a zero-argument constructor hook after field initialization in base-to-derived order. Methods dispatch on the actual class. Override parameter and return types must agree. Private fields are only accessible inside their declaring class. Struct assignment, argument passing, returns and channel sends recursively copy value fields. Class, array and synchronization references retain identity.

Unary functions are values of type Fn<A,B>. A literal such as `fn(x: i64): i64 { return x + base; }` captures visible bindings by value at creation. Each call receives a copy of that environment. Shared class fields therefore retain mutations across calls. Invoke through a local or parameter.

## Numbers

Signed i8/i16/i32/i64 and unsigned u8/u16/u32/u64 operate modulo 2 to the width. Signed values use two's complement. Integer division truncates toward zero, remainder follows the dividend and zero divisors fail execution. Narrowing drops high bits. A signed minimum divided by negative one wraps. Literals default to i64 or f64 and adapt to the expected numeric type. Fixed-width operands must agree. Explicit integer constructors convert integers. Float constructors accept numeric inputs. Floating-to-integer conversions are rejected.

f32 and f64 use IEEE binary32 and binary64. Native addition, subtraction, multiplication and division use the host's default rounding. Floating remainder uses math.Mod. Mixed number representations compare after conversion to binary64. NaN compares unequal to every value.

`number` starts with signed 64-bit storage for fitting integer literals. Exact integer arithmetic stays integral until overflow or nonintegral division. Overflow rounds the mathematical integer to binary64. Mixed arithmetic converts both operands to binary64. A floating result stays floating through subsequent arithmetic. Precision above 53 significant bits may be lost. Explicit integer primitives never automatically promote.

## Variants

T? abbreviates Option<T>. Some(x) carries T and None requires contextual typing. Optional field access lifts a field into Option. Fallback evaluates the right side only for None. Result<T,E> uses Ok and Err. A | B is a tagged Union<A,B> with explicit Left and Right injections. Result and union injections require a contextual type. Postfix ? unwraps success or returns absence or failure from the enclosing function. Error types must agree. Match evaluates the subject once, tries arms in source order and requires an unguarded arm for each tag. Payloads bind one identifier. All arms must agree with the result type.

## Coroutines and storage

`coro f(args)` evaluates arguments in the caller and schedules a named void function. All coroutines share a heap. A send synchronizes before the corresponding receive completes. For a channel of capacity C the kth receive synchronizes before send k+C completes, including C equal to zero. `select(a,b)` receives from one ready channel of equal element type. Ordering between ready alternatives is unspecified. A mutex unlock precedes the next successful lock. Atomic add returns the new signed i64 value and is sequentially consistent. Synchronize conflicting shared accesses. There are no guarantees for data races or deadlock recovery.

`array<T>(n)` zero-initializes n elements. Use at and put with i64 indices. Bounds failures terminate execution. Numeric structs inside arrays have little-endian fields aligned to their byte widths, padded to the largest field alignment. Other struct values have no public ABI. Strings are immutable byte sequences and len counts bytes.

Core operations include print, assert, gc, array, at, put, channel, send, recv, select, mutex, lock, unlock, atomic and add. Optional built-ins are sqrt, len, quote and readFile. The latter returns Result<string,string>. See the executable examples for signatures.

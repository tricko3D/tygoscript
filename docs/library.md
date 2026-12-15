# Core and standard library

The core accompanies every build. It supplies the primitive types, variants, `Fn`, `Array`, `Channel`, `Mutex`, `Atomic`, numeric constructors, `tryInt`, `sizeOf`, `typeName`, `len`, `print`, `assert`, `gc` and the array and synchronization operations in the [language reference](language.md). Calls to the optional modules use named imports and support aliases and function values.

```ts
import { parseI64 } from "std/string";
import { sqrt as root } from "std/math";

function distance(text: string): Result<f64, string> {
  let n = parseI64(text)?;
  if (n < 0) {
    return Err("negative squared distance");
  }
  return Ok(root(f64(n)));
}
```

## Selecting modules

After `. ./env.sh`, run `go build -tags minimal -o tygo-core .` for the core only. To omit particular modules use Go build tags, for example `go build -tags tygo_no_json,tygo_no_fs -o tygo-small .`. The same tags work for `-buildmode=c-shared`. An excluded module cannot be imported. This controls the Tygo API surface. Go dependencies may remain in the binary for the compiler and tooling. All programs have unrestricted native execution.

| Module | Exclusion tag | API |
| --- | --- | --- |
| `std/math` | `tygo_no_math` | Unary f64 functions sqrt, sin, cos, tan, asin, acos, atan, abs, log, exp, floor, ceil, round and trunc. Binary f64 functions pow, atan2, hypot, min and max. Zero-argument pi. |
| `std/string` | `tygo_no_string` | len, runeCount, trim, toUpper, toLower, contains, startsWith, endsWith, slice, split, join, replace, parseI64, parseF64 and format. |
| `std/collections` | `tygo_no_collections` | List and Map types and operations below. |
| `std/fs` | `tygo_no_fs` | readFile, readBytes, writeFile, writeBytes, fileSize, entries and joinPath. |
| `std/json` | `tygo_no_json` | quote, encodeJson and decodeJson. |
| `std/sync` | `tygo_no_sync` | Latch, latch, done, wait, tryLock, workers and yield. |
| `std/time` | `tygo_no_time` | monotonicNanos, unixMillis and sleepMillis. |

## Contracts

- `len` counts bytes. `runeCount` counts decoded Unicode code points. `slice(s,start,end):string?` takes a half-open range of byte offsets and yields None for invalid indices. This can split a UTF-8 sequence. `split` returns an array. `join` takes an array and a separator. `parseI64` uses base ten. Numeric parsers return a Result with string errors. `format<T>` uses the same representation as `print`, excluding private and protected fields and identifying cycles.
- `list<T>()` creates a growable reference collection. `push(items,v)` returns the new length, `pop(items)` returns an option and `toArray(items)` returns an independent snapshot. Indexing and the core length operation also apply to lists. `map<K,V>()` supports fixed integer, boolean and string keys. `insert` returns the previous value as an option, `lookup` and `remove` return optional values, `keys` returns a sorted snapshot and `mapSize` returns i64. Each operation synchronizes access and follows the language's value-copy rules.
- File paths are interpreted by the host. Reads return `Result<string,string>` or `Result<Array<u8>,string>`. Writes create or replace the named file and return `Result<bool,string>`. `entries` returns a result containing an array of names. `fileSize` returns a result containing i64 bytes. `joinPath` combines and normalizes two path parts. Calls are synchronous.
- `quote` produces a JSON string literal. `encodeJson<T>(v)` returns `Result<string,string>`. `decodeJson<T>(text)` returns `Result<T,string>`. Supported types include finite numerics, strings, bool, arrays, included lists, variants and public-field structs. Decoding cannot bypass a custom constructor. None maps to JSON null, an ordinary Some maps to the payload, and a nested option wraps a present value in an object with a Some key. Result and union tags are single-key objects. The decoder rejects unknown, duplicate or missing fields, invalid UTF-8 input bytes, trailing data and incompatible values. JSON nesting is bounded to 256 levels. Encoding rejects cycles and nonfinite numbers.
- `latch(n)` starts with a nonnegative count. Each `done` decrements it. `wait` blocks until the count reaches zero. `tryLock` attempts a nonblocking mutex acquisition. `workers()` reports the native permit count and `yield()` invites rescheduling.
- `monotonicNanos()` measures elapsed time since module initialization. `unixMillis()` reads the wall clock. `sleepMillis(ms)` returns a Result and observes cancellation.

See [collections](../examples/collections.tg), [serialization](../examples/serialization.tg) and [library calls](../examples/library.tg). To add a service, define its typed signature and implementation through `provide` in a separately tagged file. Add compile-time validation for unsupported specializations and test inclusion and exclusion.

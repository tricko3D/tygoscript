# Embedding TygoScript in a native application

Use the stable [tygo.h](../tygo.h) from the repository root and the generated `host/libtygo.dylib`. Run `./host/build` to build them and exercise the independent C applications and dynamic plugin. The generated cgo header is a build artifact. The sample library uses `@rpath/libtygo.dylib` and the C applications set a loader-relative run path. To link another host in the repository root, use `clang -I. app.c -Lhost -ltygo -Wl,-rpath,@loader_path/host -o app`.

Programs, caches, native libraries and callbacks are trusted. A successful type check cannot validate a C function pointer, a host pointer's lifetime, or a dynamic symbol's actual signature. Invalid pointers, mismatched C signatures or native faults can terminate the process.

## Quick start

```c
#include "tygo.h"
#include <stdio.h>

int main(void) {
    size_t host = TygoNew();
    long long result = 0;
    char *error = TygoEval(host,
        "function main():i64 { return 6 * 7; }", &result);
    TygoDelete(host);
    if (error) {
        fprintf(stderr, "%s\n", error);
        TygoFree(error);
        return 1;
    }
    printf("%lld\n", result);
    return result != 42;
}
```

All API calls returning `char *` return a null pointer on success or an owned NUL-terminated error on failure. Release that message with `TygoFree`. Error text may include a source location and a bounded Tygo call stack. Recoverable errors in source programs can also be returned as ordinary `Result` values.

## Ownership and lifetime

| Operation | Contract |
| --- | --- |
| `TygoNew()` | Obtain an opaque host ID. A host owns its registration map. |
| `TygoRegister(host,name,target)` | Register a borrowed C function pointer for `(i64,i64)->i64`. |
| `TygoBind(host,name,signature,target)` | Register a pointer and its exact canonical signature, for example `(f64,i32)->f64`. Compile checks the signature against the Tygo declaration. |
| `TygoEval(host,source,out)` | Borrow a NUL-terminated source string and writable `long long` for one synchronous invocation of `main():i64`. The transient program is closed on return. |
| `TygoCompile(host,source,module)` | Copy the source and snapshot registrations into an independently owned module. Supply a valid writable `size_t` output. Source is a single unit. Standard imports are available in builds that include them. |
| `TygoCall(module,name,args,count,out)` | Call a concrete exported top-level function by name. Borrow a contiguous input array for the call. A null array is permitted for zero arguments. |
| `TygoInvoke(module,function,args,count,out)` | Call a retained function or closure in the module that created it, using its runtime function signature. |
| `TygoRetain(module,value,out)` | Issue another independently disposable token for the same handle target. |
| `TygoHandleType(module,value,out)` | Return an owned string containing the declared canonical Tygo type. |
| `TygoDispose(value)` | Release one owned output, including any string, record bytes or handle root. The supplied slot becomes zero. Repeating on that cleared slot is safe. |
| `TygoUnload(module)` | Reject a busy module or one with outstanding handles. Otherwise release compiled code, native descriptors and loaded libraries. |
| `TygoDelete(host)` | Remove the registration map. Existing compiled modules retain their registration snapshots. |

Pass a distinct, writable, initially empty `TygoValue` output. Dispose of an owned result before reusing its slot. Output slots cannot alias the input vector or an input token. On failure no result is written. A bitwise copy of an owned value does not create another owner. Never dispose of borrowed input bytes. Keep borrowed inputs readable and stable until the call returns. Keep registered code and any library defining it loaded until the last module or evaluation using its snapshot has finished.

## TygoValue

- `kind` selects a tag defined in tygo.h. Zero is `TYGO_VOID`.
- Integer inputs use `bits` with sign extension to 64 bits for signed values and zero extension for unsigned values. A boolean has exactly 0 or 1. The input tag must match the declared type.
- Floating values use `real`. The host carrier is double for both float tags. A finite input that overflows f32 is rejected. An adaptive number uses `TYGO_I64` or `TYGO_F64` according to its current payload.
- Strings and public fixed-layout records use `data` and byte `length`. Embedded zeros are supported for these strings. Record fields follow the [packed layout rules](language.md#storage). Match the exact size, field alignment and byte order. Public by-value results live independently of the module until disposed.
- `TYGO_HANDLE` carries a module-scoped token in `bits`. Use it for classes, closures, arrays, variants, managed structs, encapsulated structs and other managed values. It keeps the target reachable across collections. It exposes no Go heap address. Handle arguments follow Tygo assignability and value-copy rules. Disposal invalidates that token. Stale and cross-module handles produce errors.

Modules support concurrent and reentrant calls. Each call joins its own descendants. Calls using handles participate in a shared scheduling group so already active calls can communicate through a shared channel. A blocked call cannot depend on a future call that has yet to begin. If every active managed coroutine in the group parks, execution reports deadlock. A stalled external callback or I/O operation remains outside this detection. Protect shared compound updates using Tygo synchronization. Avoid holding host locks needed by a reentrant callback.

## Calling native code from Tygo

```ts
native adjust(value: f64, steps: i32): f64;
native product(a: i64, b: i64): i64 from "./host/plugin.dylib" "product";
```

The first declaration uses a host registration. The second loads the library lazily through the system dynamic linker, resolves the symbol and releases the handle at program close. Relative paths use the process working directory. libffi prepares a nonvariadic call interface from fixed-width integers, floats, booleans, strings, void returns and supported nested fixed-layout records. The compiler checks the computed offsets, alignment and sizes against libffi. The combined argument and return size limit is 8,192 eight-byte words. The record descriptor limits are 65,536 nodes and 128 levels. Empty records, managed fields, optional layouts and adaptive numbers cannot cross this by-value foreign interface.

A native string parameter is a temporary borrowed NUL-terminated C string valid only during the call. An input containing an embedded NUL is rejected. A string result must point to a readable NUL-terminated sequence, possibly within an input, that remains valid until copied immediately after the callback returns. Tygo does not free the returned native pointer. Do not retain input pointers, unwind native exceptions through the bridge or depend on a particular worker thread.

## Reproduction

Run these commands from the repository root. Set `TYGO_BUILD_DIR` to a separate directory to preserve an existing build.

```sh
./host/build
GOEXPERIMENT=cgocheck2 ./host/build
TYGO_HOST_CHECK=race ./host/build
TYGO_HOST_CHECK=sanitize ./host/build
GOARCH=amd64 TYGO_BUILD_DIR="$(mktemp -d)" ./host/build
```

The sanitizer mode instruments the C hosts with Clang address and undefined-behavior checks. Go's race instrumentation covers Go code. Neither instruments JIT instructions. On Apple Silicon the amd64 command requires Rosetta and tests the translated target. See [simple registration](../host/main.c), [reentrant calls](../host/advanced.c), [managed handles](../host/handles.c), [plugin](../host/plugin.c) and [Tygo caller](../host/plugin.tg).

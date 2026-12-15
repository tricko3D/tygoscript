#include "tygo.h"
#include <assert.h>
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static size_t module;
static TygoValue state;
static TygoValue queue;
static pthread_mutex_t gate = PTHREAD_MUTEX_INITIALIZER;
static pthread_cond_t ready = PTHREAD_COND_INITIALIZER;
static unsigned arrived;

static void success(char *error) {
    if (error) {
        fprintf(stderr, "unexpected failure: %s\n", error);
        TygoFree(error);
        exit(1);
    }
}

static void failure(char *error, const char *part) {
    if (!error || !strstr(error, part)) {
        fprintf(stderr, "expected %s, got %s\n", part, error ? error : "success");
        exit(1);
    }
    TygoFree(error);
}

static void barrier(void) {
    assert(!pthread_mutex_lock(&gate));
    ++arrived;
    assert(!pthread_cond_broadcast(&ready));
    while (arrived < 2) assert(!pthread_cond_wait(&ready, &gate));
    assert(!pthread_mutex_unlock(&gate));
}

static TygoValue call(char *name, TygoValue *args, size_t count) {
    TygoValue result = {0};
    success(TygoCall(module, name, args, count, &result));
    return result;
}

static void *increment(void *unused) {
    (void)unused;
    for (int i = 0; i < 500; ++i) {
        TygoValue result = call("step", &state, 1);
        assert(result.kind == TYGO_VOID);
    }
    return NULL;
}

static void *sender(void *unused) {
    (void)unused;
    TygoValue result = call("write", &queue, 1);
    assert(result.kind == TYGO_VOID);
    return NULL;
}

static void has_type(TygoValue *value, char *want) {
    TygoValue t = {0};
    success(TygoHandleType(module, value, &t));
    assert(t.kind == TYGO_STRING && t.length == strlen(want) && !strcmp(t.data, want));
    TygoDispose(&t);
}

int main(void) {
    size_t host = TygoNew(), second = 0;
    success(TygoBind(host, "barrier", "()->void", barrier));
    char *program =
        "native barrier();"
        "class Counter{n:i64;protect:Mutex;}"
        "interface HasN{n:i64;}"
        "struct Label{n:i64;name:string;}"
        "export function make():Counter{return Counter(0,mutex());}"
        "export function step(x:Counter){lock(x.protect);x.n++;unlock(x.protect);}"
        "export function count(x:HasN):i64{return x.n;}"
        "export function callback(x:Counter):Fn<i64,i64>{return n=>x.n+n;}"
        "export function collect(){gc();}"
        "export function arrayValue():Array<i16>{return array<i16>(3,-12);}"
        "export function update(a:Array<i16>):i16{a[2]++;return a[2];}"
        "export function label():Label{return Label(21,\"Tygo\");}"
        "export function value(x:Label):i64{x.n++;return x.n;}"
        "export function nested():Result<Counter?,string>{return Ok(Some(make()));}"
        "export function extract(x:Result<Counter?,string>):Counter{"
        "  return match(x){Ok(Some(c))=>c,_=>make()};}"
        "export function makeChannel():Channel<i64>{return channel<i64>(0);}"
        "export function write(q:Channel<i64>){barrier();send(q,42);}"
        "export function read(q:Channel<i64>):i64{barrier();return recv(q);}"
        "export function blocked(q:Channel<i64>):i64{return recv(q);}";
    success(TygoCompile(host, program, &module));
    success(TygoCompile(host, program, &second));
    TygoDelete(host);
    TygoValue initial = call("make", NULL, 0), out = {0};
    assert(initial.kind == TYGO_HANDLE && initial.bits && !initial.data);
    has_type(&initial, "Counter");
    failure(TygoUnload(module), "live handles");
    failure(TygoCall(second, "step", &initial, 1, &out), "another module");
    failure(TygoCall(module, "update", &initial, 1, &out), "wrong handle type");
    failure(TygoInvoke(module, &initial, NULL, 0, &out), "not callable");
    failure(TygoRetain(module, &initial, &initial), "distinct output");
    failure(TygoCall(module, "count", &initial, 1, &initial), "distinct output");
    has_type(&initial, "Counter");
    success(TygoRetain(module, &initial, &state));
    assert(state.bits != initial.bits);
    TygoValue stale = initial;
    TygoDispose(&initial);
    TygoDispose(&initial);
    failure(TygoCall(module, "step", &stale, 1, &out), "unknown Tygo handle");
    success(TygoUnload(second));
    pthread_t workers[8];
    for (int i = 0; i < 8; ++i) assert(!pthread_create(&workers[i], NULL, increment, NULL));
    for (int i = 0; i < 8; ++i) assert(!pthread_join(workers[i], NULL));
    assert(call("count", &state, 1).bits == 4000);
    TygoValue fn = call("callback", &state, 1);
    has_type(&fn, "Fn<i64,i64>");
    TygoDispose(&state);
    call("collect", NULL, 0);
    TygoValue n = {.kind=TYGO_I64, .bits=42};
    failure(TygoInvoke(module, &fn, NULL, 0, &out), "argument vector");
    failure(TygoInvoke(module, &fn, &n, 1, &n), "distinct output");
    assert(n.kind == TYGO_I64 && n.bits == 42);
    success(TygoInvoke(module, &fn, &n, 1, &out));
    assert(out.kind == TYGO_I64 && out.bits == 4042);
    TygoDispose(&fn);
    TygoValue list = call("arrayValue", NULL, 0);
    has_type(&list, "Array<i16>");
    for (int i = 0; i < 30; ++i) assert((int64_t)call("update", &list, 1).bits == i-11);
    TygoDispose(&list);
    TygoValue label = call("label", NULL, 0);
    has_type(&label, "Label");
    for (int i = 0; i < 20; ++i) assert(call("value", &label, 1).bits == 22);
    TygoDispose(&label);
    TygoValue nested = call("nested", NULL, 0);
    has_type(&nested, "Result<Option<Counter>,string>");
    TygoValue inner = call("extract", &nested, 1);
    TygoDispose(&nested);
    call("collect", NULL, 0);
    assert(call("count", &inner, 1).bits == 0);
    TygoDispose(&inner);
    queue = call("makeChannel", NULL, 0);
    failure(TygoCall(module, "blocked", &queue, 1, &out), "deadlock");
    pthread_t thread;
    assert(!pthread_create(&thread, NULL, sender, NULL));
    assert(call("read", &queue, 1).bits == 42);
    assert(!pthread_join(thread, NULL));
    TygoDispose(&queue);
    success(TygoUnload(module));
    assert(!pthread_mutex_destroy(&gate));
    assert(!pthread_cond_destroy(&ready));
    puts("PASS managed values, closure roots, handle lifetime, rendezvous and 4000 shared updates");
    return 0;
}

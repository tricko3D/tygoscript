#include "tygo.h"
#include <assert.h>
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static size_t module;

static void success(char *error) {
    if (error) {
        fprintf(stderr, "unexpected failure: %s\n", error);
        TygoFree(error);
        exit(1);
    }
}

static void failure(char *error, const char *part) {
    if (!error || !strstr(error, part)) {
        fprintf(stderr, "expected '%s', got '%s'\n", part, error ? error : "success");
        exit(1);
    }
    TygoFree(error);
}

static double add_scaled(double x, int32_t n) {
    return x + n * 0.25;
}

static double replacement(double x, int32_t n) {
    return x - n * 0.25;
}

static void check_busy(void) {
    failure(TygoUnload(module), "busy");
    TygoValue value = {0};
    success(TygoCall(module, "answer", NULL, 0, &value));
    assert(value.kind == TYGO_I64 && value.bits == 42);
}

static void *exercise(void *unused) {
    (void)unused;
    for (int i = 0; i < 500; ++i) {
        TygoValue args[] = {{.kind=TYGO_F64, .real=i}, {.kind=TYGO_I32, .bits=3}};
        TygoValue value = {0};
        success(TygoCall(module, "transform", args, 2, &value));
        assert(value.kind == TYGO_F64 && value.real == i + 0.75);
    }
    return NULL;
}

typedef struct { int8_t tag; double x; } Measurement;

int main(void) {
    size_t host = TygoNew();
    long long value = 0;
    failure(TygoEval(host, NULL, &value), "missing C string");
    failure(TygoEval(host, "function main():i64{return 1;}", NULL), "missing output");
    failure(TygoEval(host, "function main():i64{unlock(mutex());return 0;}", &value), "unlocked");
    failure(TygoEval(host, "function child(){assert(false);} function main():i64{coro child();return recv(channel<i64>(0));}", &value), "assertion failed");
    failure(TygoEval(host, "function main():i64{return recv(channel<i64>(0));}", &value), "deadlock");
    success(TygoEval(host, "function main():i64{return 42;}", &value));
    assert(value == 42);
    success(TygoBind(host, "adjust", "(f64,i32)->f64", add_scaled));
    success(TygoBind(host, "checkBusy", "()->void", check_busy));
    failure(TygoCompile(host, "native adjust(n:i64):i64;", &module), "registered");
    success(TygoCompile(host,
        "native adjust(x:f64, n:i32):f64;"
        "native checkBusy():void;"
        "struct Measurement { tag:i8; x:f64; }"
        "export function answer():i64{return 42;}"
        "export function transform(x:f64,n:i32):f64{return adjust(x,n);}"
        "export function busy(){checkBusy();}"
        "export function tagged(n:i8):i8{return n;}"
        "export function adaptive(n:number):number{return n+1;}"
        "export function text(s:string):string{return s+\"!\";}"
        "export function data(m:Measurement):Measurement{m.x+=0.5;return m;}"
        "function local(){}",
        &module));
    success(TygoBind(host, "adjust", "(f64,i32)->f64", replacement));
    TygoDelete(host);
    failure(TygoEval(host, "function main():i64{return 1;}", &value), "unknown Tygo host");
    TygoValue out = {0};
    failure(TygoCall(module, "local", NULL, 0, &out), "unknown exported");
    failure(TygoCall(module, "tagged", NULL, 1, &out), "argument vector");
    TygoValue args[] = {{.kind=TYGO_F64, .real=17}, {.kind=TYGO_I32, .bits=3}};
    failure(TygoCall(module, "transform", args, 2, &args[1]), "distinct output");
    assert(args[1].kind == TYGO_I32 && args[1].bits == 3);
    success(TygoCall(module, "busy", NULL, 0, &out));
    assert(out.kind == TYGO_VOID);
    TygoValue arg = {.kind=TYGO_I64, .bits=INT64_MAX};
    success(TygoCall(module, "adaptive", &arg, 1, &out));
    assert(out.kind == TYGO_F64 && out.real == 0x1p63);
    failure(TygoCall(module, "tagged", &arg, 1, &out), "wrong argument kind");
    arg.kind = TYGO_I8;
    failure(TygoCall(module, "tagged", &arg, 1, &out), "out of range");
    arg.bits = (uint64_t)-32;
    success(TygoCall(module, "tagged", &arg, 1, &out));
    assert((int64_t)out.bits == -32);
    Measurement sample = {-1, 0.75};
    arg = (TygoValue){.kind=TYGO_RECORD, .data=(char *)&sample, .length=1};
    failure(TygoCall(module, "data", &arg, 1, &out), "wrong record size");
    arg.length = sizeof(sample);
    success(TygoCall(module, "data", &arg, 1, &out));
    assert(out.kind == TYGO_RECORD && out.length == sizeof(sample));
    Measurement m;
    memcpy(&m, out.data, sizeof(m));
    assert(m.x == 1.25 && m.tag == -1 && sample.x == 0.75);
    TygoDispose(&out);
    TygoDispose(&out);
    pthread_t threads[8];
    for (int i = 0; i < 8; ++i) assert(!pthread_create(&threads[i], NULL, exercise, NULL));
    for (int i = 0; i < 8; ++i) assert(!pthread_join(threads[i], NULL));
    arg = (TygoValue){.kind=TYGO_STRING, .data="a\0b", .length=3};
    success(TygoCall(module, "text", &arg, 1, &out));
    success(TygoUnload(module));
    assert(out.kind == TYGO_STRING && out.length == 4 && !memcmp(out.data, "a\0b!", 4));
    TygoDispose(&out);
    failure(TygoCall(module, "answer", NULL, 0, &out), "unknown Tygo module");
    failure(TygoUnload(module), "unknown Tygo module");
    puts("PASS embedding, error recovery, reentrancy, lifetime and 4000 concurrent calls");
    return 0;
}

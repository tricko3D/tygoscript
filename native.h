#ifndef TYGO_NATIVE_H
#define TYGO_NATIVE_H

#if !defined(__APPLE__) || !defined(__aarch64__)
#error The TygoScript code generator requires Darwin arm64
#endif

#include <stdint.h>
#include <stdlib.h>
#include <sys/mman.h>
#include <string.h>
#include <libkern/OSCacheControl.h>
#include <pthread.h>

static void *install(void *src, size_t n) {
    void *p = mmap(NULL, n, PROT_READ | PROT_WRITE | PROT_EXEC, MAP_PRIVATE | MAP_ANON | MAP_JIT, -1, 0);
    if (p == MAP_FAILED) return NULL;
    pthread_jit_write_protect_np(0);
    memcpy(p, src, n);
    pthread_jit_write_protect_np(1);
    sys_icache_invalidate(p, n);
    return p;
}

static uint64_t enter(void *p, uint64_t *v, uint64_t counter) {
    return ((uint64_t (*)(uint64_t *, uint64_t))p)(v, counter);
}
#endif

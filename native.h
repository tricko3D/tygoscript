#ifndef TYGO_NATIVE_H
#define TYGO_NATIVE_H

#if !defined(__APPLE__) || !(defined(__aarch64__) || defined(__x86_64__))
#error The TygoScript code generator requires macOS on arm64 or x86_64
#endif

#include <stdint.h>
#include <dlfcn.h>
#include <mach-o/loader.h>
#include <stdlib.h>
#include <sys/mman.h>
#include <string.h>
#include <libkern/OSCacheControl.h>
#include <pthread.h>

static int image_uuid(uint8_t *out) {
    Dl_info info;
    if (!dladdr((const void *)&image_uuid, &info)) return 0;
    const struct mach_header_64 *header = info.dli_fbase;
    if (!header || header->magic != MH_MAGIC_64) return 0;
    const uint8_t *ptr = (const uint8_t *)(header + 1);
    size_t left = header->sizeofcmds;
    for (uint32_t i = 0; i < header->ncmds && left >= sizeof(struct load_command); ++i) {
        const struct load_command *cmd = (const struct load_command *)ptr;
        if (cmd->cmdsize < sizeof(*cmd) || cmd->cmdsize > left) return 0;
        if (cmd->cmd == LC_UUID && cmd->cmdsize == sizeof(struct uuid_command)) {
            memcpy(out, ((const struct uuid_command *)ptr)->uuid, 16);
            return 1;
        }
        left -= cmd->cmdsize;
        ptr += cmd->cmdsize;
    }
    return 0;
}

static void *allocate_code(size_t n) {
    void *p = mmap(NULL, n, PROT_READ | PROT_WRITE | PROT_EXEC, MAP_PRIVATE | MAP_ANON | MAP_JIT, -1, 0);
    return p == MAP_FAILED ? NULL : p;
}

static void publish_code(void *dst, const void *src, size_t n) {
    pthread_jit_write_protect_np(0);
    memcpy(dst, src, n);
    pthread_jit_write_protect_np(1);
    sys_icache_invalidate(dst, n);
}

static uint64_t enter(void *p, uint64_t *v, uint64_t counter, uint8_t *data, size_t count) {
    return ((uint64_t (*)(uint64_t *, uint64_t, uint8_t *, size_t))p)(v, counter, data, count);
}
#endif

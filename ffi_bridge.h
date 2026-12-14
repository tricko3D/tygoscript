#ifndef TYGO_FFI_BRIDGE_H
#define TYGO_FFI_BRIDGE_H
#include "tygo.h"
#include <stdlib.h>
#include <dlfcn.h>
#include <string.h>
#ifdef __APPLE__
#include <ffi/ffi.h>
#else
#include <ffi.h>
#endif

typedef struct {
    ffi_cif cif;
    ffi_type **args;
    ffi_type *result;
    void *library;
    void *target;
    unsigned count;
    int returns_string;
} TygoForeign;

static void tygo_destroy_type(ffi_type *type) {
    if (!type || type->type != FFI_TYPE_STRUCT) return;
    if (type->elements) {
        for (ffi_type **field = type->elements; *field; ++field) tygo_destroy_type(*field);
    }
    free(type->elements);
    free(type);
}

static void tygo_destroy_foreign(TygoForeign *fn) {
    if (!fn) return;
    if (fn->library) dlclose(fn->library);
    tygo_destroy_type(fn->result);
    if (fn->args) {
        for (unsigned i = 0; i < fn->count; ++i) tygo_destroy_type(fn->args[i]);
    }
    free(fn->args);
    free(fn);
}

static ffi_type *tygo_type(uint32_t **cursor, uint32_t *end) {
    if (*cursor == end) return NULL;
    uint32_t kind = *(*cursor)++;
    switch (kind) {
        case TYGO_VOID: return &ffi_type_void;
        case TYGO_BOOL:
        case TYGO_U8: return &ffi_type_uint8;
        case TYGO_U16: return &ffi_type_uint16;
        case TYGO_U32: return &ffi_type_uint32;
        case TYGO_U64: return &ffi_type_uint64;
        case TYGO_I8: return &ffi_type_sint8;
        case TYGO_I16: return &ffi_type_sint16;
        case TYGO_I32: return &ffi_type_sint32;
        case TYGO_I64: return &ffi_type_sint64;
        case TYGO_F32: return &ffi_type_float;
        case TYGO_F64: return &ffi_type_double;
        case TYGO_STRING: return &ffi_type_pointer;
        case TYGO_RECORD: break;
        default: return NULL;
    }
    if (end - *cursor < 3) return NULL;
    uint32_t n = *(*cursor)++;
    uint32_t size = *(*cursor)++;
    uint32_t alignment = *(*cursor)++;
    if (!n || n > (size_t)(end - *cursor) / 2) return NULL;
    uint32_t *expected = *cursor;
    *cursor += n;
    ffi_type *type = calloc(1, sizeof(*type));
    if (!type) return NULL;
    type->type = FFI_TYPE_STRUCT;
    type->elements = calloc((size_t)n + 1, sizeof(ffi_type *));
    if (!type->elements) goto fail;
    for (uint32_t i = 0; i < n; ++i) {
        type->elements[i] = tygo_type(cursor, end);
        if (!type->elements[i]) goto fail;
    }
    size_t *actual = calloc(n, sizeof(*actual));
    if (!actual) goto fail;
    int ok = ffi_get_struct_offsets(FFI_DEFAULT_ABI, type, actual) == FFI_OK &&
             type->size == size && type->alignment == alignment;
    for (uint32_t i = 0; ok && i < n; ++i) ok = actual[i] == expected[i];
    free(actual);
    if (ok) return type;
fail:
    tygo_destroy_type(type);
    return NULL;
}

static TygoForeign *tygo_prepare(uint32_t *desc, size_t length, unsigned count) {
    TygoForeign *fn = calloc(1, sizeof(*fn));
    if (!fn) return NULL;
    fn->count = count;
    fn->returns_string = *desc == TYGO_STRING;
    uint32_t *end = desc + length;
    fn->result = tygo_type(&desc, end);
    if (!fn->result) goto fail;
    fn->args = calloc(count ? count : 1, sizeof(ffi_type *));
    if (!fn->args) goto fail;
    for (unsigned i = 0; i < count; ++i) {
        fn->args[i] = tygo_type(&desc, end);
        if (!fn->args[i]) goto fail;
    }
    if (desc != end) goto fail;
    if (ffi_prep_cif(&fn->cif, FFI_DEFAULT_ABI, count, fn->result, fn->args) != FFI_OK) goto fail;
    return fn;
fail:
    tygo_destroy_foreign(fn);
    return NULL;
}

static char *tygo_open(TygoForeign *fn, const char *path, const char *name) {
    dlerror();
    fn->library = dlopen(path, RTLD_LOCAL | RTLD_NOW);
    if (!fn->library) {
        const char *error = dlerror();
        return strdup(error ? error : "unable to open native library");
    }
    dlerror();
    fn->target = dlsym(fn->library, name);
    const char *error = dlerror();
    return error ? strdup(error) : NULL;
}

static char *tygo_invoke(TygoForeign *fn, uint64_t *words, uint64_t *result) {
    void *values[fn->count ? fn->count : 1];
    for (unsigned i = 0; i < fn->count; ++i) {
        values[i] = words;
        words += (fn->args[i]->size + 7) / 8;
    }
    ffi_call(&fn->cif, FFI_FN(fn->target), result, values);
    char *out = NULL;
    if (fn->returns_string) memcpy(&out, result, sizeof(out));
    return out;
}
#endif

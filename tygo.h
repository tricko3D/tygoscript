#ifndef TYGO_H
#define TYGO_H
#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

typedef enum {
    TYGO_VOID,
    TYGO_BOOL,
    TYGO_I8,
    TYGO_I16,
    TYGO_I32,
    TYGO_I64,
    TYGO_U8,
    TYGO_U16,
    TYGO_U32,
    TYGO_U64,
    TYGO_F32,
    TYGO_F64,
    TYGO_STRING,
    TYGO_RECORD,
    TYGO_HANDLE
} TygoKind;

typedef struct {
    uint32_t kind;
    uint64_t bits;
    double real;
    char *data;
    size_t length;
} TygoValue;

size_t TygoNew(void);
char *TygoRegister(size_t host, char *name, void *target);
char *TygoBind(size_t host, char *name, char *signature, void *target);
char *TygoEval(size_t host, char *source, long long *out);
char *TygoCompile(size_t host, char *source, size_t *module);
char *TygoCall(size_t module, char *name, TygoValue *args, size_t count, TygoValue *out);
char *TygoRetain(size_t module, TygoValue *value, TygoValue *out);
char *TygoHandleType(size_t module, TygoValue *value, TygoValue *out);
char *TygoInvoke(size_t module, TygoValue *function, TygoValue *args, size_t count, TygoValue *out);
char *TygoUnload(size_t module);
void TygoDispose(TygoValue *value);
void TygoFree(char *message);
void TygoDelete(size_t host);

#ifdef __cplusplus
}
#endif
#endif

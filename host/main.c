#include "tygo.h"
#include <stdio.h>

static int64_t sum(int64_t a, int64_t b) {
    return a + b;
}

int main(void) {
    size_t vm = TygoNew();
    char *error = TygoRegister(vm, "sum", sum);
    long long value = 0;
    if (!error) {
        error = TygoEval(vm, "native sum(a:i64,b:i64):i64; function main():i64 { return sum(19,23); }", &value);
    }
    TygoDelete(vm);
    if (error) {
        puts(error);
        TygoFree(error);
        return 1;
    }
    printf("%lld\n", value);
    return value != 42;
}

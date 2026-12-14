#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

typedef struct { float x; float y; } Point;
typedef struct { int8_t tag; Point position; double score; uint16_t count; } Particle;
typedef struct { int8_t value; } Tiny;

int64_t product(int64_t a, int64_t b) { return a * b; }
float blend(float weight, int32_t count, double offset) { return (float)(weight * count + offset); }
bool invert(bool flag) { return !flag; }
int8_t flip(int8_t n) { return -n; }
uint64_t unsigned_high(void) { return UINT64_MAX; }
double average(double a, double b, double c, double d, double e, double f, double g, double h, double i) {
    return (a + b + c + d + e + f + g + h + i) / 9;
}
const char *tail(const char *text) { return *text ? text + 1 : text; }
const char *missing(void) { return NULL; }
static int64_t stored;
void record_value(int64_t n) { stored = n; }
int64_t read_value(void) { return stored; }
Point scale(Point p, float k) { return (Point){p.x * k, p.y * k}; }
Tiny increment(Tiny t) { return (Tiny){t.value + 1}; }
Particle advance(Particle p, Point step) {
    p.position.x += step.x;
    p.position.y += step.y;
    p.score += 0.25;
    ++p.count;
    return p;
}
uint64_t particle_size(void) { return sizeof(Particle); }

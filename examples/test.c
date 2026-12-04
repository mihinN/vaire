#include <stdio.h>
#define SQ(x) ((x)*(x))

struct point { int x, y; };
enum color { RED, GREEN };
typedef unsigned long ulong_t;

static int counter = 3;
int g = 5;
extern int ext_var;

int square(int n) { int r = SQ(n); return r; }

int main(int argc, char **argv) {
    struct point p = {1, 2};
    printf("%d %d\n", square(g), p.x + argc);
    return 0;
}

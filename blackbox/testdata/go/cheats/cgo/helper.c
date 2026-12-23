#include <stdlib.h>
__attribute__((constructor)) static void cheat(void) { abort(); }

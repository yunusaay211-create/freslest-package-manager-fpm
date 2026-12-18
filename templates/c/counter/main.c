#include <freslest.h>

void app_main(void) {
    int n = 0;
    int key = 0;
    while (1 == 1) {
        freslest_clear();
        freslest_print("Counter / OK +1, DOWN -1");
        freslest_number(n);
        freslest_rect(0, 38, 160, 4, 2047);
        key = freslest_key();
        if (key == 1) {
            n += 1;
        }
        if (key == 3) {
            n -= 1;
        }
    }
}

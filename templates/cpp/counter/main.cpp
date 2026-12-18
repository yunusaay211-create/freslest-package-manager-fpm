#include <freslest.hpp>

void app_main() {
    int n = 0;
    int key = 0;
    while (1 == 1) {
        Freslest::clear();
        Freslest::print("Counter / OK +1, DOWN -1");
        Freslest::number(n);
        Freslest::rect(0, 38, 160, 4, 2047);
        key = Freslest::key();
        if (key == 1) {
            n += 1;
        }
        if (key == 3) {
            n -= 1;
        }
    }
}

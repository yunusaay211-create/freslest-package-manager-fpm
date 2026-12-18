#pragma once
#include <freslest/card.hpp>
namespace freslest {
template<size_t N>
constexpr Card& number(Card& card, const char (&label)[N], uint32_t value) {
    static_assert(N <= frestore::LineBytes + 1, "Label too long");
    char buffer[frestore::LineBytes + 10]{};
    size_t n = N - 1;
    for (size_t i = 0; i < n; ++i) buffer[i] = label[i];
    size_t first = n;
    do {
        buffer[n++] = static_cast<char>('0' + value % 10);
        value /= 10;
    } while (value);
    for (size_t i = first, j = n - 1; i < j; ++i, --j) {
        const char temp = buffer[i];
        buffer[i] = buffer[j];
        buffer[j] = temp;
    }
    return card.append(buffer, n);
}
} // namespace freslest

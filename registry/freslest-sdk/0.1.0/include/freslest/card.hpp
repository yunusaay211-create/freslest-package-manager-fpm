#pragma once
#include "frestore_card.h"

namespace freslest {
// This builder is evaluated by the S3 compiler. The OS owns rendering and input.
class Card {
    frestore::Card value_{};
    bool valid_ = true;
public:
    template<size_t N>
    constexpr Card& line(const char (&text)[N]) {
        return append(text, N - 1);
    }

    constexpr Card& append(const char* text, size_t length) {
        if (length > frestore::LineBytes || value_.count >= frestore::MaxLines) {
            valid_ = false;
            return *this;
        }
        auto& dest = value_.lines[value_.count++];
        for (size_t i = 0; i < length; ++i) {
            if (text[i] < ' ' || text[i] > '~') valid_ = false;
            dest[i] = text[i];
        }
        return *this;
    }

    constexpr bool valid() const { return valid_ && value_.count != 0; }
    constexpr frestore::Card data() const { return value_; }
};

static_assert(offsetof(frestore::Card, count) == 100 &&
              offsetof(frestore::Card, lines) == 126 &&
              sizeof(frestore::Card) == 1048, "Unexpected Freslest card layout");
} // namespace freslest

// Only the compiler-produced count and lines are used. Metadata comes from fpm.json.
#define FRESLEST_CARD(expression)                                                 \
    namespace {                                                                   \
    constexpr ::freslest::Card fpm_content = (expression);                         \
    static_assert(fpm_content.valid(), "Use 1-20 lines of 0-45 printable ASCII characters"); \
    [[gnu::used, gnu::section(".fpm.card")]]                                      \
    constexpr ::frestore::Card fpm_card_data = fpm_content.data();                 \
    }

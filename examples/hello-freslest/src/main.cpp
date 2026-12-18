#include <freslest/card.hpp>
#include "greeting.hpp"

constexpr freslest::Card make_card() {
    freslest::Card card;
    card.line(greeting);
    card.line("");
    card.line("Built with C++ for ESP32-S3.");
    card.line("Press BACK to return.");
    return card;
}

FRESLEST_CARD(make_card());

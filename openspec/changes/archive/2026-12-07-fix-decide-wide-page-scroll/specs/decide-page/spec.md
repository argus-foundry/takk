## ADDED Requirements

### Requirement: One screen with scrolling columns

At every width and orientation Decide SHALL be exactly as tall as the viewport and the document SHALL NOT scroll. The header SHALL stay at the top edge and the queue controls bar at the bottom edge. In the wide layout the cards, the board sidebar and the annotation panel SHALL each scroll on their own; in the narrow layout the content between header and bar SHALL scroll as one. Scrolling to the end SHALL leave the last card ending at or above the bar's top edge. Safe-area insets SHALL be applied as padding inside the header and the bar, not on the page root. Scroll keys pressed with nothing focused SHALL scroll the cards.

#### Scenario: Wide touch device in landscape

- **WHEN** a touch device about 954 by 671 CSS pixels scrolls a long board to its end
- **THEN** the document's scroll position stays 0, the header is at the top, and the bar's bottom edge meets the viewport's bottom edge below the last card

#### Scenario: Scroll keys on desktop

- **WHEN** nothing is focused and the reader presses Page Down
- **THEN** the cards scroll and the header and bar stay in place

## ADDED Requirements

### Requirement: Action bar anchored to the viewport bottom

The queue controls bar SHALL sit at the bottom edge of the viewport at every width and orientation, including on devices with safe-area insets, whether the page is at rest or scrolled to its end. The page SHALL NOT leave a band, a gap or revealed content beneath the bar, and SHALL NOT let the bar cover the last card: scrolling to the end SHALL leave the last card ending at or above the bar's top edge. The header SHALL stay at the top edge of the viewport the same way. Safe-area insets SHALL be applied as padding inside the header and the bar, not on the page root.

#### Scenario: Large bottom inset

- **WHEN** a touch device reports a bottom safe-area inset and the person scrolls a long board to its end
- **THEN** the bar's bottom edge meets the viewport's bottom edge and the last card ends above the bar

#### Scenario: Landscape dual-screen size

- **WHEN** Decide opens at about 1288 by 906 CSS pixels with safe-area insets
- **THEN** the bar sits at the bottom of the screen and the header at the top

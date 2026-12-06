## Why

Between 481 and 600 CSS pixels wide, which is the Claude desktop app's browser pane, the Decide header was crowded. The "0 queued · 3 boards" total wrapped onto two lines and "Question 1 of 2" was cut off. The docs said the header folds into the Menu button at 600 pixels and below, but the page only folded at 480. Above 600, adding the "Back to Argus" link left the totals wrapping until about 690 pixels.

## What changes

The header folds into the Menu button at 720 pixels and below, so every width from 320 to 1440 pixels fits on one line without clipping. Above 720 pixels every control stays in the header. The phone layout at 480 pixels and below (Boards drawer, title-row board menu, two-row header) is unchanged. The queued/board total no longer wraps. A browser check covers 520, 560, 600, 601, 720, 721, 800 and 900 pixels with a two-decision board.

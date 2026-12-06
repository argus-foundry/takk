## Decision

Fold the header at 720 pixels rather than make every control shrink. The wide header needs about 690 pixels for the product name, totals, pager, "Back to Argus", Settings and shortcuts button, so the next breakpoint with room to spare is 720. A separate media query drives the fold; the 480 pixel query still drives only the phone layout (board menu in the title row). The earlier 600 to 900 pixel rule is replaced because it only held when the header wrapped, which is the crowding being fixed.

The totals pill is `white-space: nowrap` and the brand and tools do not shrink, so an unfolded header never wraps or clips.

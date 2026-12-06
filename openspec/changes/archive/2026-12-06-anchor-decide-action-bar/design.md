## Decision

Pad the safe-area inset into the bars instead of the root. The header gets `padding-top` of the top inset and an offset of `--bar-total` (its height plus the inset) wherever the rail, toolbar and scroll margins used the header height. The action bar already padded its bottom edge with the bottom inset. The phone layout's fixed-height column uses `100dvh` because the bars now carry the insets.

## Rejected

Nudging the action bar's offset by the inset: a sticky element at the end of a padded root still leaves a band, and any offset is wrong when the inset changes with orientation.

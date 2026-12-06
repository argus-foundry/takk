## Why

On a touch device with large safe-area insets (the reported iPhone Duo in landscape through Argus), the action bar was drawn well above the bottom of the screen with an empty band under it. The page also lost its sticky header, and the last card's text ran behind the bar. The cause was the safe-area insets being padded onto the page root, which put a band beneath the sticky bar once the page was scrolled to its end.

## What changes

The safe-area insets are padded into the header and the action bar themselves, so each bar fills its inset and the page root has no padding. The action bar sits at the bottom edge of the viewport at every size and orientation, and the page's last card can always scroll clear of it.

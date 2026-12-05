# Decide

Decide is the review page. The rail on the left (the **Boards** drawer on a phone) lists your boards with their decision, FYI, action and todo counts.

## Empty boards

A board with nothing open, counting deferred items as open, is folded away. The bottom of the rail shows **Show N empty boards**. Choose it to show those boards in their usual place, and **Hide empty boards** to fold them again. The choice is remembered in this browser for the whole installation. The board you have open always stays in the rail, and a parent board stays as a heading while any of its child boards is shown. Those headings are not counted in N. A board comes back as soon as something is posted to it.

## Remove a board

Open the board, choose **⋯** (Board actions) next to its name, then **Remove board**. Decide asks you to confirm. Removing archives the board: it leaves the rail, and its items, history, members and settings are kept. Agents can still read it, answer on it and acknowledge its notices.

Archived boards are listed under **Archived boards** at the bottom of the rail. Choose **Restore** to bring one back. Responses you queued on a board are set aside while it is archived and come back when you restore it. A review link to an archived board opens another board and points you at the Archived boards list. An agent brings a board back by posting to it or by calling the `board_unarchive` MCP tool. Agents and host integrations cannot archive boards.

The demo board and **Getting started** can be removed like any other board. Getting started archives itself when you finish the walkthrough by closing its last card. Unfinished domain setup todos keep it in the rail.

Boards that an embedding host created with an external key have no **Remove board** unless the host sets `embed.Options.AllowArchiveHostBoards`.

## The rail dot

A dot next to a board means you have a response queued on one of its open items, or an open item needs another look. Decide keeps unsent responses in this browser. When a fresh install reuses board and item IDs, a saved response that belonged to an item from the earlier install is discarded instead of being attached to the new item.

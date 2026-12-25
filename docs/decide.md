# Decide

Decide is the review page. The rail on the left (the **Boards** drawer on a phone) lists your boards with their decision, FYI, action and todo counts.

## Items left

The number above a board's tabs is what you can act on now: open decisions, FYIs and ready actions, plus custom item types that are not marked quiet. Todos and tasks are never counted, and neither are deferred or sent-back items, so a board holding only those says **0 items left**. The tabs and the rail still count every type.

An action waiting on a trigger is not counted either, until the agent says the trigger is met. It stays in the Actions tab, marked **Later**. When the number is zero and actions are waiting, **N waiting** beside it takes you to them.

## Blocking items

A blocking item means an agent is stuck until you act. Each board with one shows a warning pill with an icon and the number in the board list, and the selected board shows **N blocking** beside **items left**. Press it to go to the first blocking item. Its tab is marked too, and blocking items are listed first. On a phone the board picker says **N blocking elsewhere** when another board has one.

The count follows **items left**: a deferred, sent-back or resolved item is not counted, and one with a queued **Done** or **Send back** leaves at once. A custom item type counts when its `blocking` field is true and the type is not marked quiet. With nothing blocking, nothing is shown.

## After you submit

You keep your place. The card you were on stays where it is on screen, even as answered cards around it leave. If that card was one you submitted, the next unanswered one takes over.

The result floats in a small message above the **Submit** bar, or over the header when it would cover the card's buttons. **Answers sent** goes away after a few seconds, or when you dismiss it. If something could not be sent, the message stays until you deal with it, and **Show item** takes you to the first one that needs another look.

## Search

The **🔍** button at the right of the header, on every board, opens a search box. Press `/` to open it from the keyboard. Type an item number, such as `3939` or `#3939`, or any text. Search covers every board you can review, archived boards and resolved items included, and lists open items first. The matching item comes first for a number, followed by items whose subject, body or note contain it. Each result shows the item number, subject, board and whether it is open or resolved. Press Enter to open the first result, use the up and down arrows to pick another, or click or tap one. Escape closes the box.

## Empty boards

A board with nothing open, counting deferred and sent-back items as open, is folded away. The bottom of the rail has a small **Show empty boards** switch with the number of folded boards beside it. Turn it on to show those boards in their usual place, and off to fold them again. The choice is remembered in this browser for the whole installation. The board you have open always stays in the rail, and a parent board stays as a heading while any of its child boards is shown. Those headings are not counted in N. A board comes back as soon as something is posted to it.

## Board toolbar

The row under a board's counts holds its item type tabs and, at the right end, the **⋯** (Board actions) menu. On a phone the **⋯** sits at the right end of the board name row instead.

- **Show deferred (N)** appears only while the board has a deferred item, or while deferred items are shown so you can hide them again. The `D` shortcut does nothing on a board with none.
- **Show history** is in the **⋯** menu, and changes to **Hide history** while history is open. It is offered once the board has finished items.
- Use the arrow keys, Home and End to move through the menu. Escape, Tab or a click elsewhere closes it.

## What you are about to send

Pressing a response button chooses it, and pressing it again keeps it chosen. To take it back, use **Clear queued response** (or **Undo** on a folded card, or the `X` key). The card says what Submit will send, such as **Done, with your note** or **Comment only · stays open**, and so does **Review queued**. A folded card whose item will stay open shows a comment mark instead of a check mark.

A note you type without choosing a response is a comment, and the item stays open. After you submit it, the card shows it under **You commented** for as long as the item is open.

## Send an action or todo back

An action card has two buttons: **Done** (key `1`) and **Send back** (key `2`). A todo you have not started has **Done**, **Dropped**, **Start it** and **Send back** (keys `1` to `4`). Use **Send back** when you cannot or will not do the step, and say why with a note, an annotation or a reply image. A reason is required.

The agent is told the item was sent back, was not done (nor, for a todo, started), and why. The card stays on the board as **Sent back** with your reason, and stops counting as waiting on you. It comes back as open and unread when the agent updates it. If you change your mind, mark it **Done**; a sent-back todo can also be started or dropped. A todo you already started cannot be sent back, and a sent-back item cannot be deferred. A note sent on its own is still a comment and leaves the item open.

## Edited items

When an agent materially edits an item, the card shows a **Changed** badge until you mark it read. **What changed** opens on the card with the agent's note, if it left one, and compares the version before the edit with the current one: the fields that changed, body lines marked **+** (added) and **−** (removed), and decision options that were added, removed, edited or moved, plus any change to the recommendation. Only the latest edit is compared, and only for an item you had read before the agent edited it; an item edited before you ever read it just shows its current version. Task rows in the Tasks list do not show the badge. **Mark read** clears the badge and folds the comparison into **Previous version**, which stays on the card and in history.

If you had chosen an answer but not submitted it, the card says **Draft needs review**. Your note and annotations are kept, even across a reload. Reconfirm your choice, or pick another if the option you chose is gone, before you submit. While **Submit** is unavailable, hovering it says why.

An agent can also reopen a decision you already submitted. It comes back to the open list as **Changed after you answered**, with your earlier answer shown as stale. Nothing is preselected, and marking the edit read does not bring the old answer back. Answer the revised question to close it again. If its board was archived, reopening brings the board back.

## Narrow screens

At 720 pixels wide and below, which includes the Claude desktop app's browser pane, the header keeps the product name and the board pager. The queued and board totals, **Back to Argus** (when Decide is embedded in Argus), **Settings** and **Keyboard shortcuts** move into one **☰** Menu button at the right end. Wider windows show them in the header on one line. The phone layout, where the board rail becomes a **Boards** drawer, applies at 480 pixels and below.

## Remove a board

Open the board, choose **⋯** (Board actions) at the right end of the tab row, then **Remove board**. Decide asks you to confirm. Removing archives the board: it leaves the rail, and its items, history, members and settings are kept. Agents can still read it, answer on it and acknowledge its notices.

Archived boards are listed under **Archived boards** at the bottom of the rail, just above the empty-boards switch. Choose **Restore** to bring one back. Responses you queued on a board are set aside while it is archived and come back when you restore it. A review link to an archived board opens another board and points you at the Archived boards list. An agent brings a board back by posting to it or by calling the `board_unarchive` MCP tool. Agents and host integrations cannot archive boards.

The demo board and **Getting started** can be removed like any other board. Getting started archives itself when you finish the walkthrough by closing its last card. Unfinished domain setup todos keep it in the rail.

Boards that an embedding host created with an external key have no **Remove board** unless the host sets `embed.Options.AllowArchiveHostBoards`.

## The rail dot

A dot next to a board means you have a response queued on one of its open items, or an open item needs another look. Decide keeps unsent responses in this browser. When a fresh install reuses board and item IDs, a saved response that belonged to an item from the earlier install is discarded instead of being attached to the new item.

## Inside a host's frame

A host that serves Decide on its own origin can show it in a frame. Only same-origin pages can: other sites, and Settings, are refused. In a frame there is no **Submit & close**, and ⇧⌘↵ submits like **Submit**. The host's return link opens in the whole window, and Settings opens in a new tab.

## Opening Decide in the Claude desktop app

By default `/takk` and **view takk board** open Decide in your own browser. In the Claude desktop app you can turn on **Open the board in the Claude desktop app's browser pane** in Settings (see [Settings](settings.md#claude-desktop-browser-pane)). It is off by default because Claude can operate the board as you in that pane, including answering your decisions.

## ADDED Requirements

### Requirement: A chosen response stays chosen
Pressing a response button by click, double click, repeated click, tap or key SHALL leave that response chosen. It SHALL NOT clear it or change it to a different response, including on a card reopened from its folded line. The one exception is that Dismiss on an FYI with a note, annotation or image means Comment and dismiss. Only Clear queued response, Undo, the X key or choosing another response SHALL remove or replace a chosen response. An open card with a queued response SHALL offer Clear queued response beside the description of what will be sent. A note, annotation or image added before or after choosing Done SHALL be submitted as Done with that content in one response.

#### Scenario: Done pressed again
- **WHEN** a person writes a note, chooses Done, reopens the card and presses Done or the 1 key again
- **THEN** Done stays chosen and Submit sends one done response carrying the note

#### Scenario: A note added after Done
- **WHEN** a person chooses Done and then writes a note or attaches an image
- **THEN** Submit sends done with that content, the action closes and its card leaves

#### Scenario: The item changed before the response arrived
- **WHEN** Submit is refused because the item changed
- **THEN** the chosen response stays, and is sent only after the person reconfirms it

#### Scenario: Undo
- **WHEN** a person presses Clear queued response on a card with Done chosen
- **THEN** nothing is queued for that item

### Requirement: Say what will be sent
An open card with a queued response, its folded line and the Queued responses page SHALL describe in words what Submit will send: the response, the note, the number of images and annotations, and that the item stays open when it does. A note without a chosen response SHALL read "Comment only · stays open". Text that will not be sent with the response SHALL be named as not sent. A folded line for a response that leaves the item open SHALL carry a neutral comment mark instead of the check mark.

#### Scenario: Done with a note
- **WHEN** a person has a note and Done chosen
- **THEN** the card says "Done, with your note"

#### Scenario: Comment only
- **WHEN** a person has only typed a note on an action
- **THEN** the card says "Comment only · stays open"

### Requirement: Show sent comments
An open item's card SHALL show the comments the person has sent on it, each headed "You commented", with the text, annotations and images. It SHALL still show them after a reload. A long comment SHALL stay readable without filling the page. Content removed by redaction SHALL NOT be shown again.

#### Scenario: A comment leaves the item open
- **WHEN** a person submits a note alone on an action and reloads the page
- **THEN** the card shows "You commented" with the note

#### Scenario: A redacted version
- **WHEN** a comment quoted or pictured a version that is later redacted
- **THEN** the card keeps the person's own text and shows neither the quote nor the image

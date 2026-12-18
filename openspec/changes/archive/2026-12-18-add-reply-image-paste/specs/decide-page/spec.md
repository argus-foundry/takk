## ADDED Requirements

### Requirement: Attach images in the reply composer

Decide SHALL accept clipboard images pasted into the note field and image files dropped on it. The composer SHALL accept PNG, JPEG, WebP or GIF images without a per-reply count limit. It SHALL resize and re-encode images over 2 MiB before upload and preserve in-cap GIFs. It SHALL show a thumbnail and an accessible Remove control for each accepted image, and show a reason when an image is rejected. Text paste SHALL continue to work. Images SHALL count as content for open comments and FYI Comment and dismiss. Removing the last image SHALL clear an implicit comment if there is no remaining comment content. Required answer notes SHALL still require text.

#### Scenario: Paste a screenshot into an answer

- **WHEN** a reviewer chooses an answer and pastes a supported screenshot into its note field
- **THEN** Decide shows a removable thumbnail and includes the image when that answer is submitted

#### Scenario: Drop an image into an open comment

- **WHEN** a reviewer drops a valid image onto the note field without choosing an answer
- **THEN** the image alone can queue a comment where permitted and submitting it leaves the item open

#### Scenario: Shrink a large clipboard screenshot

- **WHEN** a reviewer pastes a 6 MiB PNG into a reply with other images
- **THEN** Decide stages the resized image in a separate upload of at most 2 MiB and includes it with the other images on submission

### Requirement: Recover image drafts and preview them safely

Decide SHALL retain locally drafted images and immutable pending attachment payloads across reloads in the same browser and review scope. A revision conflict SHALL preserve images for explicit reconfirmation. If the item can no longer be answered, the reviewer SHALL be able to download the unsent local images. Decide SHALL use only same-origin protected image routes and local blob URLs for previews. Framed Decide SHALL use the same reply flow and SHALL preserve the draft and offer standalone Decide when its host proxy refuses the attachment request.

#### Scenario: The connection drops after a reply is saved

- **WHEN** a reply with an image is saved but its browser response is lost, and the reviewer reloads and retries
- **THEN** the original receipt is recovered with one attachment and the reply is not queued again

#### Scenario: The proxy refuses a framed upload

- **WHEN** a reviewer submits an image from framed Decide and the host rejects the upload route or request size
- **THEN** the image stays in the draft, the failure is visible and Decide gives the reviewer a standalone route to retry

#### Scenario: The agent edits the item before submission

- **WHEN** an image draft is queued against a revision that is no longer current
- **THEN** the draft keeps its images and requires the reviewer to reconfirm against the current revision

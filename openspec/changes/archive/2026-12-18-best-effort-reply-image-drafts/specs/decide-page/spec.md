## MODIFIED Requirements

### Requirement: Recover image drafts and preview them safely

Decide SHALL persist locally drafted images on a best-effort basis across reloads in the same browser and review scope. When browser image storage fails, Decide SHALL keep new draft images usable in memory for the current page and continue staged uploads independently of storage. Decide SHALL retain immutable pending attachment payloads across reloads in the same browser and review scope. A revision conflict SHALL preserve available images for explicit reconfirmation. If the item can no longer be answered, the reviewer SHALL be able to download the unsent local images. Decide SHALL use only same-origin protected image routes and local blob URLs for previews. Framed Decide SHALL use the same reply flow and SHALL preserve the draft and offer standalone Decide when its host proxy refuses the attachment request.

#### Scenario: Browser image storage fails

- **WHEN** browser storage cannot open the draft image database or persist a pasted image
- **THEN** Decide shows the image preview, stages the upload and includes the image when the reviewer submits the reply

#### Scenario: The connection drops after a reply is saved

- **WHEN** a reply with an image is saved but its browser response is lost, and the reviewer reloads and retries
- **THEN** the original receipt is recovered with one attachment and the reply is not queued again

#### Scenario: The proxy refuses a framed upload

- **WHEN** a reviewer submits an image from framed Decide and the host rejects the upload route or request size
- **THEN** the image stays in the draft, the failure is visible and Decide gives the reviewer a standalone route to retry

#### Scenario: The agent edits the item before submission

- **WHEN** an image draft is queued against a revision that is no longer current
- **THEN** the draft keeps its images and requires the reviewer to reconfirm against the current revision

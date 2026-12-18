## MODIFIED Requirements

### Requirement: Stage and read scoped reply images

The service SHALL accept one image per review-session PUT to `/api/v1/boards/{board}/items/{item}/reply-attachments/{attachment}` with a caller-generated opaque ID and expected revision. It SHALL enforce the 25 MiB binary cap, verify the actual image format against PNG, JPEG, WebP and GIF, and reject invalid or oversized image data. An identical PUT SHALL be idempotent and changed content under the same ID SHALL be rejected. The existing JSON response endpoint SHALL accept distinct `attachment_ids` staged in the same review session without imposing an image count cap. Authorized reads at `/api/v1/boards/{board}/receipts/{principal}/{action}/attachments/{attachment}` SHALL require the same scope and grants as receipt reads and return the original bytes of a live attachment belonging to that receipt. Browser writes SHALL retain Origin and CSRF validation. Image responses SHALL use the validated MIME type and carry no-store and nosniff headers.

#### Scenario: An image claims a false media type

- **WHEN** a reviewer submits HTML labeled as PNG or sends a body larger than 25 MiB
- **THEN** the request fails and the service stages no image

#### Scenario: A reviewer opens a full-size receipt image

- **WHEN** an authorized caller fetches a staged and accepted 12 MiB PNG
- **THEN** the response matches the original bytes

#### Scenario: A page session tries to fetch an image from another board

- **WHEN** a browser has a valid review session for a different board and requests a known attachment URL
- **THEN** the service refuses to return the image

#### Scenario: Retry the accepted JSON response

- **WHEN** a caller repeats an accepted action with the same payload and attachment IDs
- **THEN** it receives the original receipt subject to current redaction, without an additional image binding or notice

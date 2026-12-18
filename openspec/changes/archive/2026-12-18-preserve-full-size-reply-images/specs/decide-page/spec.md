## MODIFIED Requirements

### Requirement: Attach images in the reply composer

Decide SHALL accept clipboard images pasted into the note field and image files dropped on it. The composer SHALL accept PNG, JPEG, WebP or GIF images without a per-reply count limit. It SHALL stage original bytes unchanged for supported images up to 25 MiB and within the 8192-pixel per-edge and 32-megapixel (32 × 1024 × 1024 pixels) canvas limits. It SHALL attempt resizing and re-encoding when an image exceeds either limit. Each image SHALL be staged in a separate PUT. It SHALL show a thumbnail and an accessible Remove control for each accepted image, and show a reason when an image is rejected. Text paste SHALL continue to work. Images SHALL count as content for open comments and FYI Comment and dismiss. Removing the last image SHALL clear an implicit comment if there is no remaining comment content. Required answer notes SHALL still require text.

#### Scenario: Paste a screenshot into an answer

- **WHEN** a reviewer chooses an answer and pastes a supported screenshot into its note field
- **THEN** Decide shows a removable thumbnail and includes the image when that answer is submitted

#### Scenario: Drop an image into an open comment

- **WHEN** a reviewer drops a valid image onto the note field without choosing an answer
- **THEN** the image alone can queue a comment where permitted and submitting it leaves the item open

#### Scenario: Preserve a full-size clipboard screenshot

- **WHEN** a reviewer pastes a 12 MiB PNG with a 5000-pixel long edge within the canvas limits
- **THEN** Decide stages the original bytes unchanged

#### Scenario: Shrink a large clipboard screenshot

- **WHEN** a reviewer pastes a PNG larger than 25 MiB into a reply with other images
- **THEN** Decide stages the resized image in a separate upload of at most 25 MiB and includes it with the other images on submission

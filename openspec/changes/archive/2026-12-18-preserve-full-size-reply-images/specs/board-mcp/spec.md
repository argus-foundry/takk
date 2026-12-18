## MODIFIED Requirements

### Requirement: Fetch receipt attachments as MCP images

`board_receipt` SHALL return live image descriptors containing the attachment ID, verified MIME type and byte size. `board_receipt_attachment` SHALL accept `board_id`, `principal_id`, `action_id` and `attachment_id` and apply the same authorization as a receipt read. It SHALL return one native MCP image content block over both stdio and Streamable HTTP, with a long edge at most 2048 pixels and at most 3.5 MiB before base64 encoding. It SHALL return the original bytes and MIME type when both limits are met. Otherwise the service SHALL derive and cache a smaller copy encoded as JPEG or, if the derived image has transparency and fits the byte limit, PNG. The board pull guidance SHALL tell agents to retrieve relevant images before acknowledging the notice.

#### Scenario: An agent receives an image without access to the data directory

- **WHEN** an authorized agent follows the notice to its receipt and fetches an image by ID from either MCP transport
- **THEN** the client receives one image content block within the pixel and byte limits

#### Scenario: The original already fits

- **WHEN** the original is within both MCP limits
- **THEN** the image block contains its unchanged bytes and verified MIME type

#### Scenario: A caller guesses another receipt’s attachment ID

- **WHEN** an agent that can read a receipt requests an image associated with a different receipt
- **THEN** the tool yields no image bytes

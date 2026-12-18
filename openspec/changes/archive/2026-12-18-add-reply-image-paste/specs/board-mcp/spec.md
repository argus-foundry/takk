## ADDED Requirements

### Requirement: Fetch receipt attachments as MCP images

`board_receipt` SHALL return live image descriptors containing the attachment ID, verified MIME type and byte size. `board_receipt_attachment` SHALL accept `board_id`, `principal_id`, `action_id` and `attachment_id` and apply the same authorization as a receipt read. It SHALL return one native MCP image content block containing the validated image bytes and MIME type over both stdio and Streamable HTTP. The board pull guidance SHALL tell agents to retrieve relevant images before acknowledging the notice.

#### Scenario: An agent receives an image without access to the data directory

- **WHEN** an authorized agent follows the notice to its receipt and fetches an image by ID from either MCP transport
- **THEN** the client receives an image content block with the original validated bytes and MIME type

#### Scenario: A caller guesses another receipt’s attachment ID

- **WHEN** an agent that can read a receipt requests an image associated with a different receipt
- **THEN** the tool yields no image bytes

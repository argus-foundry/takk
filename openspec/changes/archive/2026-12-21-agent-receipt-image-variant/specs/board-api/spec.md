## ADDED Requirements

### Requirement: Read the agent variant of a receipt attachment

`GET /api/v1/boards/{board}/receipts/{principal}/{action}/attachments/{attachment}` SHALL accept an optional `variant` query parameter. Omitting it or specifying `original` SHALL return the original. Specifying `agent` SHALL return the stored agent copy, reuse the original if it fits the agent limits, or derive the copy through the shared agent image read when needed. Agent bytes SHALL fit within 2048 pixels on the longest edge and 3.5 MiB. Any other variant, including an empty or repeated value, SHALL be rejected with HTTP 400. Both variants SHALL enforce receipt authorization, board visibility and attachment redaction, use the media type of the returned bytes, and carry no-store and nosniff headers.

The Go client SHALL expose `GetAgentReplyImage` to request the agent variant with its configured authentication and return the binary bytes and response media type. HTTP failures SHALL use the client's standard API error type.

#### Scenario: Fetch the stored agent copy

- **WHEN** an authorized caller requests the agent variant of a live attachment with a stored copy
- **THEN** the response contains that copy's bytes and media type

#### Scenario: Fetch an attachment that already fits the agent limits

- **WHEN** an authorized caller requests the agent variant of an attachment whose original fits the agent limits
- **THEN** the response contains the original bytes and media type

#### Scenario: Select the original

- **WHEN** an authorized caller omits the variant or selects `original`
- **THEN** the response contains the original bytes and media type

#### Scenario: Request an invalid variant

- **WHEN** an authorized caller specifies an unsupported, empty or repeated variant
- **THEN** the service returns HTTP 400

#### Scenario: Read a protected attachment

- **WHEN** an unauthenticated caller requests the agent variant, a caller cannot view its receipt, or the attachment has been redacted
- **THEN** the service returns the corresponding error without image bytes

#### Scenario: Fetch through the Go client

- **WHEN** a caller requests the agent image using an authenticated Go client
- **THEN** the client sends the request to the agent variant route and returns the binary response and media type

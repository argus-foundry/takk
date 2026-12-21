## Context

The shared board service already reads both original and agent images and applies the same receipt authorization and redaction rules.

## Goals

Expose the size-limited bytes and their actual media type through the existing REST route and configured Go client.

## Decisions

- Select the existing service read method from the optional query parameter. Use the selected image's media type for the response.
- Share the Go client's existing request setup and HTTP error handling with the binary download.

## Risks and tradeoffs

Resizing can change the image format, so responses carry the agent copy's media type. The Go client returns the response header along with the bytes.

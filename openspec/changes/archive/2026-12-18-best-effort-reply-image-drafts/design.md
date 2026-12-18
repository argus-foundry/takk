## Context

WebKit can fail either opening the image database or writing a Blob. Both errors currently stop the staged upload.

## Goals / Non-Goals

Keep paste, previews and upload retries usable during storage failures. Preserve reload recovery when storage is available.

## Decisions

Keep draft Blobs in a page-local map and start staged uploads independently of persistence. Store image bytes and their MIME type in IndexedDB and keep reading existing Blob entries. Log the first storage failure once per page.

## Risks / Trade-offs

Every open draft image uses memory until the draft is cleared or the page closes. The image size cap still applies to each image.

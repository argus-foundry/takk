## Why

A decision whose options used the ids `A` and `B` was rejected: option ids had to be lowercase. Short letter ids are a natural way to name choices, and nothing in answering, annotating or showing a decision depends on their case.

## What changes

- Decision option ids accept uppercase letters. Ids are kept and matched exactly as posted.
- `other` stays reserved, in any case.
- `require_alternate_note` without `recommended` is rejected by naming both properties instead of `fields.options is not valid`.

## Capabilities

### Modified capabilities

- `board-mcp`: the decision options shape and its errors.

## Impact

Takk validation, the options shape text, the board-usage skill and the plugin version. Hosts that validate option ids themselves (Argus does, and shows a generic error) need their own change.

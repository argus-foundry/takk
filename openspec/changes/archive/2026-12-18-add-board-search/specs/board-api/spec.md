## ADDED Requirements

### Requirement: Search items across boards

The service SHALL provide `GET /api/v1/search?q=` for agent bearer and browser review credentials. It SHALL search only boards the caller can read, including archived boards, and include open, deferred and resolved items. A `q` that is digits with an optional leading `#` SHALL return the item with that number first when readable. Every query SHALL also match items whose subject, body or reviewer note contains the text, case-insensitively for ASCII letters. Results SHALL list open items before resolved ones and carry the item number, subject, kind, state, whether it is resolved, its board ID, the board's title and whether that board is archived. The optional `limit` SHALL default to 20 and be at most 50. A blank, over-long or repeated `q`, or an invalid `limit`, SHALL be rejected as invalid.

#### Scenario: Find an item by number

- **WHEN** a reviewer searches `#3` and item 3 is on a board they can read
- **THEN** item 3 is the first result with its board's title

#### Scenario: Find text across boards

- **WHEN** two boards each have an item whose body contains "Deploy" and a caller searches `deploy`
- **THEN** both items are returned, open items before resolved ones

#### Scenario: Items on unreadable boards stay hidden

- **WHEN** a caller searches for the number or text of an item on a board outside their scope or on a hidden board
- **THEN** the results omit it

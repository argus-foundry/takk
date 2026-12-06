## Why

A project that had never used the board showed no board in the Claude Code band until the agent made its first board tool call (18 seconds in one run). Aaron chose to connect at startup.

## What changes

The stdio proxy registers the project credential when the session starts, instead of on the first tool call. It is fail-soft: with no server it retries about once a second for two minutes, any other failure ends it, and the first tool call registers as before.

## Tradeoff

Every project directory where Claude starts a session gets a credential and a project agent in the local database, even if the board is never used.

## MODIFIED Requirements

### Requirement: Recovery when board tools are missing

The quickstart skill and the board usage skill SHALL tell the agent that when the board tools are not available in the session, and the plugin is not disabled there, it tells the person to run `/reload-plugins` in Claude Code, and does not run the MCP command by hand or reach the board another way.

#### Scenario: Setup ran but the tools are absent

- **WHEN** the quickstart skill finishes and the session has no board tools
- **THEN** the agent ends by telling the person to run `/reload-plugins`.

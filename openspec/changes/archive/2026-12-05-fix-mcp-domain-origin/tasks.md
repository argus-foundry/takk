## 1. Proxy address and refusals

- [x] 1.1 Use the loopback address for MCP when the browser domain is active, and drop the domain from the approved origins
- [x] 1.2 Report 401 and 403 separately with accurate messages
- [x] 1.3 Retry once after a 401 when the token file changed or this process registered the credential

## 2. Tests and docs

- [x] 2.1 Regression tests for domain mode, concurrent registration, registration after a restart and recovery
- [x] 2.2 Release notes

## 1. Service and REST

- [x] 1.1 Add `ResetBoardKinds` and `BoardKindSettings` to the service
- [x] 1.2 Report `follows_default`, accept `follows_default: true` and reject ambiguous bodies in the board settings handler

## 2. Client

- [x] 2.1 Add `FollowsDefault` to `client.BoardSettings` and `ResetBoardKinds`; make `SetBoardSettings` send only the list

## 3. Tests and docs

- [x] 3.1 Service, REST and embedded client tests
- [x] 3.2 Document the endpoint in `docs/settings.md`
- [x] 3.3 Add the v0.11.0 release notes

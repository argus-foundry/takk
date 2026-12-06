# Settings

Use the gear in Decide to open Settings. The local owner can change the board address, defaults for new boards, the item types agents post and when to use each one, idle-session wake, whether the Claude desktop app opens the board in its browser pane, the macOS login service, and server configuration. A server setting that needs a restart shows the command after you save it. The local login service setting reflects the launchd installation for the running data directory.

Under Appearance, select a theme to preview it, then choose Save changes. The selection applies to the board, Decide, Settings, and onboarding. Prism is the default. System uses Sparse in light mode and Prism in dark mode. Ink offers higher contrast and stronger focus rings.

Embedded hosts can set an initial theme with `embed.Options.Theme` and persist updates with `Server.SetTheme`. `Server.Theme` returns the effective selection. A saved value in the data directory's `config.toml` takes precedence over the startup option. Valid built-in IDs are `prism`, `sparse`, `bookish`, `springtime`, `ink`, `terminal`, `afterglow`, `brassworks`, and `system`. Use `custom-<file-stem>` for a TOML file under `themes/`. Embedded hosts can read those files and apply the selection to Decide. The authoring tools run on the standalone service.

## Item types

Item types are the categories agents file board items under, such as decision or FYI. The Item types section of Settings lists every type in the installation, and each change applies as soon as you make it, without the page's Save button. The API, the MCP tools and `config.toml` call a type a `kind`, so examples on this page that show a literal field, path or key use that word.

- **When and how to use it.** Each type has guidance that tells agents when to post it and how to word it. Edit it and choose **Save guidance**. Agents receive the guidance of every type that is on in the MCP server instructions when their session starts, so clients such as Claude Code and Codex have it in context without a tool call. A running session keeps the instructions it started with; agents call `board_kinds` for the current list.
- **Built-in types.** Decision, FYI, Action and Todo are always listed. Turn one off to hide it on every board, or edit its guidance and use **Reset to default** to restore the original. Built-in types cannot be deleted.
- **Your types.** **Add type** asks for a label, a key and guidance. The key is suggested from the label as `local/<label>`; any `namespace/name` in lowercase letters, digits, `-` and `_` works. A new type has the same shape as FYI: a subject and body, open until the human dismisses it (with or without a comment) or the agent that posted it withdraws it. It is offered at once on every board that uses the default list. Saving new guidance publishes the type's next version; existing items keep the version they were posted with.
- **Delete.** Your types have a delete button that asks for confirmation. Deleting removes the type from every board, and agents can no longer post it. Existing items of the type stay, still render and can still be answered and closed. Adding a type with the same key later brings it back as a new version.
- **Types added by the host app.** Types that an embedding host or another API caller published are listed read-only with **Added by the host app**. The host manages them, so they have no switch or delete button.

Turning a type off applies on every board: it disappears from `board_kinds` and the MCP instructions, and a post of it is rejected with an error that names Settings > Item types. Turning it on again restores it on every board whose list includes it. At least one type must stay on.

Boards without their own list use the default list: the `kinds` value in `config.toml` (or `embed.Options.Settings.EnabledKinds` for an embedded host) followed by every type added in Settings. Turning on a built-in type that the `kinds` value leaves out adds it there. API callers can still give a board its own list with `PATCH /api/v1/boards/{board}/settings`; reading that endpoint returns the board's configured list, including types that are turned off. A board with its own list does not pick up types added later. Send `{"follows_default": true}` to the same endpoint (or call `client.ResetBoardKinds`) to return it to the default list; reads report `follows_default` so callers can tell the two apart. Send exactly one of `kinds` and `follows_default`.

The page uses owner-only endpoints, available in standalone and embedded Settings with the same session, origin and CSRF checks as other Settings writes:

| Method and path | Body | Result |
| --- | --- | --- |
| `GET /api/v1/settings/kinds` | | `{"kinds": [...]}` with `key`, `label`, `guidance`, `default_guidance`, `customized`, `origin` (`builtin`, `settings` or `host`), `version` and `enabled` |
| `POST /api/v1/settings/kinds` | `{"label", "key", "guidance"}` | 201 and the new type |
| `PATCH /api/v1/settings/kinds/{key}` | exactly one of `{"guidance": "..."}`, `{"reset_guidance": true}` or `{"enabled": false}` | the changed type |
| `DELETE /api/v1/settings/kinds/{key}` | | 204 |

Invalid input returns 400 with a message. Changing a host type or deleting a built-in type returns 403. The typed client offers `ListKindSettings`, `CreateKindSetting`, `UpdateKindSetting` and `DeleteKindSetting` with an owner session.

MCP servers can notify clients when prompts or resources change, but the board's MCP transport is stateless and cannot push notifications, so the guidance is not offered as a prompt or resource. `board_kinds` is the live source.

## Embedded Settings page

Embedded hosts can mount the same Settings page by setting `embed.Options.SettingsPage`:

```go
server, err := embed.New(ctx, embed.Options{
	DataDir:  dir,
	Settings: embed.Settings{AllowOverride: true},
	SettingsPage: &embed.SettingsPage{
		Owner: "host-human", // the HumanID passed to Bootstrap
		Host:  hostSettings, // optional embed.HostSettings
	},
})
```

The server then serves `/settings`, `/settings/settings.js`, `/settings/settings-kinds.js`, `/settings/settings.css`, `GET` and `PATCH /api/v1/settings`, `DELETE /api/v1/settings/themes/{theme}` and the [item type endpoints](#item-types), and Decide shows the gear link. The page also loads `/decide/theme.js`, `/decide/themes.css`, `/decide/custom-themes.css`, `/decide/style.css` and `/decide/transport.js`. Every path is root-relative, so a reverse proxy that forwards these paths can serve the page. Only the owner's browser session can read or change settings, with the usual origin and CSRF checks.

The embedded page shows the theme, the owner's display name, default board mode, default board name, board overrides, the Item types section and event retention. It stores them in `config.toml` in the host's data directory. Saved board defaults replace the matching `Options.Settings` values immediately and on every later start. A display name saved on the page also updates the owner immediately. While the page is enabled, `Bootstrap` keeps a saved name and ignores `BootstrapOptions.HumanName`, so a host can pass its own name on every start without overwriting the owner's choice. Until a name is saved, the host's name applies. The page does not show or accept the board address, login service, idle-session wake, namespace, listener, port or TLS settings.

A host can add its own fields with `embed.HostSettings`. `ReadSettings` returns `embed.HostSettingsView` with `[]embed.SettingField` and an optional `RestartMessage`. Every host key must start with `host.` (`embed.HostSettingPrefix`). Fields without a group appear under Host. On save, the board sends the changed host keys to `UpdateSettings` and then saves its own keys only if the host accepts them. Wrap a validation error with `embed.ErrInvalid` to show its message. The restart notice shows `RestartMessage` while any host field has `RestartPending` set.

## Add a setting

1. Add the typed field and TOML tag to `internal/config/config.go`, or use a virtual field for a setting stored outside TOML.
2. Add one definition to the registry in `internal/config/settings.go`. Give it a key, group, label, description, default value, and a pointer to the field. Use `choice` for enumerated values, `restart` for values read only at process startup, and the validator argument for single-field rules. Use an apply hook if a field also changes derived values.
3. If first-run setup should ask about the setting, attach its question, recommendation, and card-specific options with `withOnboarding`. Register the answer and the next step in the onboarding workflow.

The API schema and Settings controls are built from the registry. The default, validation, and persistence are shared with the server. For settings used after startup, connect the runtime consumer and test its behavior. Run `make build test vet` and `make e2e` after changes.

## Claude desktop browser pane

**Open the board in the Claude desktop app's browser pane** is off by default. When it is on, `/takk`, `/takk open` and **view takk board** in the Claude desktop app open Decide in the app's built-in browser pane instead of your own browser. It affects only the Claude desktop app, and the plugin falls back to your browser whenever the pane or the setting is unavailable. The plugin checks that the pane tab really loaded, reuses an open Decide tab, and press ⇧⌘B shows the pane if it is hidden. A tab that does not load within about ten seconds is closed and Decide opens in your browser instead.

**Risk:** in that pane Claude can read the page and click, so it can operate the board as you, including answering your decisions. Your own browser is out of its reach. Only you can change the setting: it needs your Decide browser session, and no MCP tool or agent token can set it. First-run setup asks about it and presents both answers as fine; the risk is explained here, not on the card. An embedding host's Settings page does not show it.

The plugin reads the setting through `takk open --print --pane`, which prints a one-use review link only while the setting is on and otherwise exits with an error and no output. The pane's link uses the server's loopback address (`http://localhost:<port>`) even when you use the domain, because the pane blocks a domain page's styles and scripts; your own browser keeps the domain.

# Bread MUD

A braille-native Telnet and direct TLS client for text MUD and MOO worlds on Leaven-enabled braille readers.

- [Download Bread MUD for NLS eReader 3.1.0](https://github.com/mforzano/bread-mud/releases/latest)
- [User guide: install, add a world, connect, and play](docs/user-guide.md)
- [Openbread package submission](https://git.librebraille.org/LibreBraille/openbread/pulls/76)

The Openbread recipe targets NLS eReader 3.1.0 and Braille Reader 2.6.0. Only NLS eReader 3.1.0 has been tested on a physical reader. Once the package appears in your Openbread feed, install it from Package Manager.

## On the reader

Open **Online Services → Bread MUD**. When you have saved worlds, they appear above **Add world** and focus starts on the first saved world, without connecting. With no saved worlds, focus starts on **Add world**. Choose a saved world to connect, edit its settings, or remove it. Start a connection with **Connect to [world]**.

Choose **Add world** to enter its name, host (DNS hostname or IP only), and port. The port starts blank for a new world and shows the saved port when editing. Select **Plain Telnet** or **Direct TLS** to save. **Back**, **Cancel**, or native Exit on that transport screen returns to the world list without saving. Cancel or native Exit in an earlier prompt discards the draft and returns to the screen where you started Add or Edit. In the world list, **Close** returns to the eReader menu.

For a named TLS endpoint, enter the certificate's hostname rather than its IP address. TLS 1.2+ verifies the server certificate and hostname using the reader's system trust (including the Entware CA bundle if installed); it never retries in plaintext. Plain Telnet is unencrypted. The app doesn't install CA certificates or change reader-wide settings.

- **Command** is the last native row. Activate it to edit in your usual braille table, then press Enter to commit and send. It leaves edit mode and returns to **Command** if the firmware wraps to the first row. Press Enter again on **Command** to edit the next command. Commands are sent as entered, without trimming, splitting on semicolons, or interpreting slash commands. A successful socket write clears the submitted text if it is still there, without changing the status or moving focus. The write is not proof of server action. Connection changes and errors remain readable on the status row.
- **Previous command** and **Next command** put an earlier command in **Command** and focus it for review. They never send it for you. History holds up to 32 entries in memory for the current world screen. New entries appear after the socket write succeeds; earlier entries stay available while a write is pending. **Reconnect** starts a new connection without replaying anything. **Disconnect** stops the connection and stays in the game screen. **Back** stops the connection and returns to the world’s menu. A new game screen starts with empty history and transcript.
- With **Command** focused and not being edited, **Space+dots 1 and 3** recalls the previous command, and **Space+dots 4 and 6** recalls the next. If the firmware owns a chord or its binding cannot be checked, use the corresponding button. The shortcuts do not send anything or move through transcript blocks.
- Use **Command** for login too. Passwords and tokens typed there are not hidden: successful sends can be recalled from this screen's in-memory history and shown in its `Sent:` transcript markers. Prefer TLS for credentials. Bread MUD does not save login details to disk or log in automatically.
- Read and pan the native transcript rows between **Back** and **Command**. From **Command** outside edit mode, ordinary Up (Space+dot 1) reads the newest available line. The newest line updates in place while Command has focus; earlier rows catch up when you leave Command. Updates that would replace a line you're reading wait until you move off it. Incoming output does not move focus or overwrite your draft.
- **Previous command block:** Space with dots 2 and 3. From **Command** or text below `Sent: look`, this lands on `Sent: look`; read forward from there. **Next command block:** Space with dots 5 and 6. From the last block, Next returns to **Command** without changing its draft. These are reading commands, not the **Previous command** and **Next command** history actions.
- On the NLS eReader, **Space+H** (dots 1, 2, and 5) opens the game context menu with **Previous command block**, **Next command block**, and **Back**. Back dismisses the menu without moving to another block. Use the menu if firmware owns either shortcut. The SDK does not intercept these shortcuts or open the game context menu while actively editing **Command**; leave the edit first. The app checks for a native binding before taking either chord.
- The transcript holds the latest 64 rows, including unfinished prompts and `Sent:` markers. Markers represent commands whose local socket write succeeded; they are not server acknowledgments or inferred response boundaries. Worlds may mix unsolicited text with replies or echo commands themselves. Unsent commands do not create markers. Old markers leave with their rows.

The app connects directly to the selected world. V1 handles UTF-8 text, CRLF Telnet line endings, ECHO/SUPPRESS-GO-AHEAD and remote EOR negotiation, and common ANSI terminal formatting. It declines unsupported Telnet options such as MCCP, GMCP, and STARTTLS. It does not emulate a terminal screen.

## Saved worlds and upgrades

On the Linux ARM reader, Bread MUD stores world names, endpoints, and TLS choices in `/opt/var/lib/bread-mud/worlds.json` on Leaven's Entware storage, not in the firmware's user configuration directory. No transcript, credentials, command history, login scripts, telemetry, or automatic command replay is saved. The app creates its own directory with mode `0700` and its files with mode `0600`; the package does not own the state directory.

On the first launch after upgrading, if there is no saved world file in Entware, Bread MUD copies a valid legacy `bread-mud/worlds.json` from the app user's former Go config directory (`$XDG_CONFIG_HOME`, or `$HOME/.config` when unset). It never replaces an existing destination or changes the original file. A private `.legacy-worlds-migrated` marker records that the first launch handled migration, even when no legacy file existed. Keep this marker when restoring a backup or clearing the world list. An older release continues to use its own config file; any changes made there after rolling back are not imported automatically on re-upgrade.

If Entware is missing, read-only, or the world file cannot be read, Bread MUD shows **Saved worlds are unavailable. World changes are disabled.** It does not fall back to the old directory. Restore writable Entware access or recover the saved file before reopening the app. Non-reader host development builds still use the Go user config directory and do not attempt this migration.

## Build and verify

The package follows the existing Bread ARMv7/hard-float workflow using Go 1.27.4, Zig 0.15.2, Python 3.14.9, and pinned Bread SDK `e36973ea30e89bf7620b8ce0aa2cf7b881e1d09e`. It needs `bread-app-runtime >= 0.4-5` and `bread-menuext >= 0.4-2` on the reader. `GO`, `ZIG`, and `PYTHON` can be explicit local executable paths. The SDK checkout is read-only during build.

```sh
sdk=.upstream/sdk
git clone https://git.librebraille.org/LibreBraille/bread-sdk.git "$sdk"
git -C "$sdk" checkout e36973ea30e89bf7620b8ce0aa2cf7b881e1d09e
mkdir -p build
zig cc -std=c11 -UNDEBUG -Wall -Wextra -Werror -Wno-unused-parameter \
  -I"$sdk/runtime/source" native/ui_test.c -o build/ui-test
./build/ui-test
BREAD_MUD_UI_FIXTURE="$PWD/build/ui-test" go test -v -count=1 .
go vet .
sh build-arm.sh "$sdk"
```

If building the fixture with Zig on Windows, name its output `build/ui-test.exe` and set `BREAD_MUD_UI_FIXTURE` to its absolute Windows path. The build validates the ARM ELF and native ABI, then reads back the IPK in `dist/`. The payload contains only two Bread MUD binaries, its own menu registration, and the Go license, with explicit parent directories. It has no maintainer scripts or bundled runtime. No Go module outside the standard library is required.

The host tests use real loopback plain and TLS sockets, including fragmented Telnet, certificate rejection, disconnect, and no command replay on reconnect. They also test world setup, including initial focus, port defaults, and cancellation. The C bridge fixture separates the root’s logical cursor from its first displayed label, with SDK-boundary cases for rows arriving before and after native focus, saved and empty lists, ordinary reopen, and explicit navigation without delayed refocus. It also tests Enter with and without a firmware wrap, ordinary Up below and at the rolling row limit, draft protection, history recall, both block shortcuts, and both menu choices. For device acceptance after an authorized install, send `look` and a second harmless command. Check that sending settles on **Command** without a status flash. Once a reply arrives, check that one ordinary Up shows the newest line and that ordinary Up and pan still work. Check separately that an incoming reply does not disturb a draft you are editing or a line you are reading. On **Command** with editing closed, try Space+dots 1 and 3, then Space+dots 4 and 6. Verify that they recall the same values as the buttons without sending or moving to a transcript block. Also check initial world focus, Add/Edit cancellation, and both block shortcuts and **Space+H** choices. Host checks do not establish physical chord delivery or braille focus behavior.

## Updating Openbread

The app source stays here on GitHub. Openbread’s separate recipe pins a source archive and its SHA-256. Openbread builds its own IPK and publishes it after the recipe PR is merged and the feed is rebuilt. That package includes the [MIT application license](LICENSE) alongside the Go license and uses the firmware gate generated by `breadpkg`.

For a new app version, publish the GitHub release, update the Openbread recipe to the new immutable source archive and checksum, and validate it against each target feed before submitting a recipe PR. A new app version starts at package revision `-1`; a packaging-only change to a version already published in Openbread increments that revision instead. Publishing on GitHub alone doesn’t update the feed.

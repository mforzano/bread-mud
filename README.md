# Bread MUD

A braille-native Telnet client for text MUD and MOO worlds on a Leaven-enabled NLS eReader. This is not a ZGP/RS Games GUI client or a shell wrapper.

## On the reader

Open **Online Services → Bread MUD**. Choose **Add world** to enter its name, host (DNS hostname or IP only), and port, then select **Plain Telnet** or **Direct TLS**. Choose a saved world to connect, edit its settings, or remove it. Start a connection with **Connect to [world]**. For a named TLS endpoint, enter the certificate's hostname rather than its IP address. TLS 1.2+ verifies the server certificate and hostname using the reader's system trust (including the Entware CA bundle if installed); it never retries in plaintext. Plain Telnet is unencrypted. The app doesn't install CA certificates or change reader-wide settings.

- **Command** is the last native row. Activate it to edit in your usual braille table, then press Enter to commit and send. Enter ends editing without moving to another row; press Enter again on **Command** to edit the next command. Commands are sent as entered, without trimming, splitting on semicolons, or interpreting slash commands. A successful socket write clears the submitted text if it is still there, without changing the status or moving focus. The write is not proof of server action. Connection changes and errors remain readable on the status row.
- **Previous command** and **Next command** put an earlier ordinary command in **Command** and focus it for review. They never send it for you. History holds up to 32 entries in memory for the current world screen. New entries appear after the socket write succeeds; earlier entries stay available while a write is pending. **Reconnect** starts a new connection without replaying anything. **Disconnect** and **Back to world** stop the connection. A new world screen starts with empty history and transcript.
- For passwords, tokens, or a `connect` command containing credentials, use **Send credential (not saved)**, not the ordinary Command field. Enter the whole line the world expects. The native prompt suppresses speech but still shows the input in braille. Nothing entered in this prompt enters command history or gets echoed locally into the transcript; the server may send back what it receives. Prefer TLS for credentials.
- Read and pan the native transcript rows between **Back to world** and **Command**. New output does not move the cursor into the transcript or overwrite the command. If an update would replace the row you're reading, it waits until you move off that row or explicitly navigate. **Jump to latest** still goes to the newest retained row.
- **Previous command block:** Space+dots 2–3. From **Command** or text below `Sent: look`, this lands on `Sent: look`; read forward from there. **Next command block:** Space+dots 5–6. From the last block, Next returns to **Command** without changing its draft. These are reading commands, not the **Previous command** and **Next command** history actions.
- On the NLS eReader, **Space+H** (dots 1–2–5) opens the game context menu with **Previous command block**, **Next command block**, and **Jump to latest**. Use the menu if firmware owns either shortcut. The SDK does not intercept these shortcuts or open the game context menu while actively editing **Command**; leave the edit first. The app checks for a native binding before taking either chord.
- The transcript holds the latest 64 rows, including unfinished prompts and `Sent:` markers. Markers represent ordinary commands whose local socket write succeeded; they are not server acknowledgments or inferred response boundaries. Worlds may mix unsolicited text with replies or echo commands themselves. Credential sends, unsent commands, and automatic replay do not create markers. Old markers leave with their rows.

Only world names, endpoints, and TLS choices are stored in `bread-mud/worlds.json` under the app user's config directory. No transcript, credential, command history, login scripts, telemetry, or automatic command replay. The app connects directly to the selected world. V1 handles UTF-8 text, CRLF Telnet line endings, ECHO/SUPPRESS-GO-AHEAD and remote EOR negotiation, and common ANSI terminal formatting. It declines unsupported Telnet options such as MCCP, GMCP, and STARTTLS. It does not emulate a terminal screen.

## Build and verify

The package follows the existing Bread ARMv7/hard-float workflow using Go 1.27.4, Zig 0.15.2, Python 3.14.9, and pinned Bread SDK `e36973ea30e89bf7620b8ce0aa2cf7b881e1d09e`. It needs `bread-app-runtime >= 0.4-5` and `bread-menuext >= 0.4-2` on the reader. `GO`, `ZIG`, and `PYTHON` can be explicit local executable paths. The SDK checkout is read-only during build.

```sh
sdk=.upstream/sdk
git clone https://github.com/LibreBraille/bread-sdk "$sdk"
git -C "$sdk" checkout e36973ea30e89bf7620b8ce0aa2cf7b881e1d09e
go test -v -count=1 .
go vet .
mkdir -p build
zig cc -std=c11 -Wall -Wextra -Werror -Wno-unused-parameter \
  -I"$sdk/runtime/source" native/ui_test.c -o build/ui-test
./build/ui-test
sh build-arm.sh "$sdk"
```

If building the fixture with Zig on Windows, name its output `build/ui-test.exe`. The build validates the ARM ELF and native ABI, then reads back `dist/v0.1.2/bread-mud_0.1.2-1_armv7-3.2.ipk`. The payload contains only two Bread MUD binaries, its own menu registration, and the Go license, with explicit parent directories. It has no maintainer scripts or bundled runtime. No Go module outside the standard library is required.

The host tests use real loopback plain and TLS sockets, including fragmented Telnet, certificate rejection, disconnect, and no command replay on reconnect. The native bridge fixture checks row mutation, focus-sensitive deferral, explicit jumps, key registration, menu fallback, composer protection, and silent credential flags at the SDK boundary. For device acceptance: after an authorized install, save a harmless test endpoint, send `look` and a second harmless command, use both block shortcuts from inactive **Command** and the transcript, try the **Space+H** menu, and verify **Jump to latest**. Confirm incoming text does not interrupt panning or typing. Host checks do not establish physical chord delivery or braille focus behavior.

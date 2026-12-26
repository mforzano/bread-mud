# Bread MUD user guide

Bread MUD connects to text MUD and MOO worlds from a Leaven-enabled braille reader. The game sends plain text, and you play by typing commands. Bread MUD is not a client for the RS Games graphical interface.

## Install and open

- [Download Bread MUD from GitHub](https://github.com/mforzano/bread-mud/releases/latest) for a Leaven-enabled NLS eReader 3.1.0. The direct IPK requires `bread-app-runtime` 0.4-5 or newer and `bread-menuext` 0.4-2 or newer. If you already use `opkg` on the reader, install the downloaded IPK with `opkg install /path/to/package.ipk` (replace the path with the actual file).
- When Bread MUD is available in your Openbread feed, install **Bread MUD** from Package Manager and follow any reboot prompt. The [Openbread submission](https://git.librebraille.org/LibreBraille/openbread/pulls/76) lists the two targets: NLS eReader 3.1.0 and Braille Reader 2.6.0. Only NLS eReader 3.1.0 has been tested on a physical reader. The Braille Reader 2.6.0 package passed build and dependency checks.
- Find the app under **Online Services → Bread MUD**.

## Saved worlds after upgrading

Bread MUD saves the world list on Entware storage at `/opt/var/lib/bread-mud/worlds.json` so it doesn't depend on the firmware's user configuration folder. The first launch copies the old list if the new location is empty, leaving the original alone. If a list is already saved in Entware, it takes priority. Rolling back to an older release uses the old list; edits made there won't be copied automatically when you upgrade again.

If you see **Saved worlds are unavailable. World changes are disabled.**, the app has not switched to a different storage location. Check that Leaven's Entware storage is available and writable, and then reopen Bread MUD.

## Add or edit a world

1. Choose **Add world**. After you save a world, it appears above **Add world**. The world list starts on the first saved world without connecting.
2. Enter a **Name** that you’ll recognize, the **Host** (hostname or IP address, without a URL scheme), and the **Port** provided by the game. New ports start blank. Editing an existing world shows its saved port.
3. Choose **Plain Telnet (not encrypted)** or **Direct TLS (verify certificate)**, according to the game’s instructions. For TLS, use the server hostname that matches its certificate. **Back**, **Cancel**, or the reader’s Exit command on this screen returns to the world list without saving.
4. Select your saved world, then choose **Connect to [world]**. The same world menu has **Edit world**, **Remove world**, and **Back**. Removing a world asks for confirmation.

## Send commands and read replies

1. Select **Command** and press Enter to edit. Type a command in your usual braille table, then press Enter to send. Try `look` if your world supports it.
2. Focus stays on **Command** after sending. Press Enter to edit again, or press **Space + dot 1** once to read the newest line already received. Use ordinary navigation and panning to read the transcript.
3. To read a reply from the top, use the previous transcript block shortcut to land on the `Sent:` line and read forward. A `Sent:` line means the command was written to the connection. A game can echo commands or send its own messages at any time, so Bread MUD marks your sent commands rather than guessing where replies begin or end.
4. If the game asks you to log in, use **Command**. It’s the same field you use to play. Commands can be read back from the current screen’s history and transcript; those aren’t saved to disk. Plain Telnet sends text unencrypted.

## Braille shortcuts

Hold Space with the listed dots together. Leave text editing before using these shortcuts.

- **Space + dot 1:** From **Command**, move to the newest transcript line. From there, use the reader’s ordinary navigation.
- **Space with dots 1 and 3:** With **Command** selected, recall the previous command into the field. Use the **Previous command** button for the same action.
- **Space with dots 4 and 6:** With **Command** selected, move forward through command history. Use the **Next command** button for the same action. Recalling text never sends it.
- **Space with dots 2 and 3:** Move backward to a `Sent:` command block. From **Command**, start at the latest sent command.
- **Space with dots 5 and 6:** Move forward to the next `Sent:` command block. Past the last block, return to **Command** without replacing your draft.
- **Space + H (dots 1, 2, and 5):** On NLS, open the game context menu. It contains **Previous command block** and **Next command block**. Use those if your firmware handles either block chord itself. **Back** dismisses the menu without moving to another block. For history, use the buttons if its chords aren’t available.

## Disconnect, reconnect, go back, or close

- **Disconnect** closes the connection and leaves you on the game screen.
- **Reconnect** attempts a new connection to the same world. It doesn’t replay commands, including a send the app couldn’t confirm.
- In the game, **Back** closes the connection and returns to that world’s menu. In the world’s menu, **Back** returns to your saved worlds. A new game screen starts with empty history and transcript. History keeps the latest 32 commands and the transcript keeps the latest 64 rows while you’re on that screen.
- In the saved worlds list, **Close** returns to the eReader menu. The reader’s Exit command (Space + E) follows the same navigation when you are not editing text.

For help, [open a GitHub issue](https://github.com/mforzano/bread-mud/issues). Include the reader model, firmware version, and the action or braille chord that didn’t work. Use a harmless example command rather than including login text.

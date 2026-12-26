package main

import (
	"bufio"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Screen and action IDs are mirrored in native/ui.c for special widgets.
const (
	root         = 0
	details      = 1
	game         = 2
	nameDialog   = 10
	hostDialog   = 11
	portDialog   = 12
	tlsDialog    = 13
	removeDialog = 14
	notice       = 16
	addWorld     = 1
	closeRow     = 2
	worldStart   = 100
	connectRow   = 1
	editWorld    = 2
	removeWorld  = 3
	detailsBack  = 4

	disconnectRow = 3
	reconnectRow  = 4
	previousRow   = 6
	nextRow       = 7
	gameBack      = 8
	commandRow    = 9
	tlsNo         = 1
	tlsYes        = 2
	tlsCancel     = 3
	tlsBack       = 4
)

type uiEvent struct {
	kind        string
	screen, row int
	text        string
}
type application struct {
	out                      io.Writer
	path                     string
	startupNotice            string
	worlds                   []world
	selected, screen, dialog int
	editing                  world
	editIndex                int
	active                   world
	connection               *link
	ready, pending, dirty    bool
	clearPending             bool
	sentCommand              string
	status                   string
	transcript               transcript
	history                  history
	err                      error
}

func newApp(out io.Writer, path string, worlds []world) *application {
	return &application{out: out, path: path, worlds: worlds, selected: -1, editIndex: -1}
}

func hx(s string) string {
	if s == "" {
		return "-"
	}
	return hex.EncodeToString([]byte(s))
}
func (a *application) cmd(f string, args ...any) {
	if a.err == nil {
		_, a.err = fmt.Fprintf(a.out, f+"\n", args...)
	}
}
func appendRow(b *strings.Builder, id int, label string) { fmt.Fprintf(b, " %d %s", id, hx(label)) }
func (a *application) home() {
	a.screen = root
	var b strings.Builder
	b.WriteString("rows 0")
	for i, w := range a.worlds {
		appendRow(&b, worldStart+i, w.Name)
	}
	appendRow(&b, addWorld, "Add world")
	appendRow(&b, closeRow, "Close")
	a.cmd("%s", b.String())
}
func (a *application) detailsRows() {
	w := a.worlds[a.selected]
	var b strings.Builder
	b.WriteString("rows 1")
	appendRow(&b, connectRow, "Connect to "+w.Name)
	scheme := "Plain Telnet (not encrypted)"
	if w.TLS {
		scheme = "Direct TLS (verified certificate)"
	}
	appendRow(&b, 90, fmt.Sprintf("%s, %s, port %d", scheme, w.Host, w.Port))
	appendRow(&b, editWorld, "Edit world")
	appendRow(&b, removeWorld, "Remove world")
	appendRow(&b, detailsBack, "Back")
	a.cmd("%s", b.String())
}
func (a *application) message(text string) {
	a.dialog = notice
	a.cmd("message %d %s", notice, hx(text))
}
func (a *application) value(id int, label, initial string) {
	a.dialog = id
	a.cmd("value %d %s %s", id, hx(label), hx(initial))
}
func (a *application) edit(i int) {
	a.editIndex = i
	a.editing = world{}
	if i >= 0 {
		a.editing = a.worlds[i]
	}
	a.value(nameDialog, "World name", a.editing.Name)
}
func (a *application) portPrompt(label string) {
	initial := ""
	if a.editing.Port != 0 {
		initial = strconv.Itoa(a.editing.Port)
	}
	a.value(portDialog, label, initial)
}
func (a *application) save(ws []world) {
	if err := saveWorlds(a.path, ws); err != nil {
		a.message("Could not save the world list. No changes were applied.")
		return
	}
	a.worlds = ws
	if a.screen == root {
		a.home()
	} else {
		a.detailsRows()
	}
}
func (a *application) acceptValue(e uiEvent) {
	switch e.screen {
	case nameDialog:
		a.editing.Name = strings.TrimSpace(e.text)
		if validateWorld(world{Name: a.editing.Name, Host: "localhost", Port: 23}) != nil {
			a.value(nameDialog, "Enter a world name of up to 128 UTF-8 bytes", "")
			return
		}
		a.value(hostDialog, "World hostname or IP", a.editing.Host)
	case hostDialog:
		if e.text != strings.TrimSpace(e.text) || validateWorld(world{Name: a.editing.Name, Host: e.text, Port: 23}) != nil {
			a.value(hostDialog, "Enter a hostname or IP, without scheme, brackets or port", a.editing.Host)
			return
		}
		a.editing.Host = e.text
		a.portPrompt("World port")
	case portDialog:
		port, err := strconv.Atoi(strings.TrimSpace(e.text))
		if err != nil || port < 1 || port > 65535 {
			a.portPrompt("Enter a port from 1 through 65535")
			return
		}
		a.editing.Port = port
		a.dialog = tlsDialog
		initial := 0
		if a.editing.TLS {
			initial = 1
		}
		a.cmd("tls %d %d", tlsDialog, initial)
	}
}
func (a *application) showGame(w world) {
	a.screen = game
	a.active = w
	a.transcript = transcript{}
	a.history = history{}
	a.status = ""
	a.cmd("game %d 0", game)
	a.dirty = true
}
func (a *application) detach() {
	if a.connection != nil {
		a.connection.cancel()
		a.connection = nil
	}
	a.ready = false
	a.pending = false
	a.clearPending = false
	a.sentCommand = ""
}
func (a *application) connect(reconnect bool) {
	wasPending := a.pending
	a.detach()
	if reconnect {
		a.transcript.add("\nConnection restarted\n")
		a.dirty = true
	}
	a.connection = openLink(a.active, nil)
	if wasPending {
		a.setStatus("Connecting. Previous send unconfirmed; not replayed.")
	} else {
		a.setStatus("Connecting to " + a.active.Name)
	}
}
func (a *application) setStatus(s string) {
	if a.status != s {
		a.status = s
		a.cmd("status %d %s", game, hx(s))
	}
}
func (a *application) submit(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	if !a.ready || a.connection == nil {
		a.setStatus("Not connected. Nothing sent.")
		return
	}
	if a.pending {
		// A second commit is a newer draft even if its text is identical.
		a.clearPending = false
		a.setStatus("A command is still being sent. New input was not sent.")
		return
	}
	frame, err := frameCommand(text)
	if err != nil {
		a.setStatus(err.Error())
		return
	}
	if !a.connection.send(frame) {
		clear(frame)
		a.setStatus("Connection unavailable. Nothing sent.")
		return
	}
	a.pending = true
	a.clearPending = true
	a.sentCommand = text
}
func (a *application) connectedStatus() string {
	if a.active.TLS {
		return "Connected with TLS: " + a.active.Name
	}
	return "Connected, not encrypted: " + a.active.Name
}
func (a *application) onWire(e wireEvent) {
	switch e.kind {
	case "text":
		a.transcript.add(e.text)
		a.dirty = true
	case "connected":
		a.ready = true
		a.setStatus(a.connectedStatus())
	case "sent":
		// A successful socket write is not a connection transition.
		if a.pending {
			a.history.remember(a.sentCommand)
			a.transcript.markCommand(a.sentCommand)
			a.dirty = true
			if a.clearPending {
				a.cmd("clear %d %s", game, hx(a.sentCommand))
			}
		}
		a.pending = false
		a.clearPending = false
		a.sentCommand = ""
	case "send-failed":
		a.detach()
		a.setStatus("Send unconfirmed. Disconnected; reconnect manually.")
	case "closed", "read-failed":
		s := "Disconnected. Reconnect manually."
		if a.pending {
			s = "Disconnected. Send unconfirmed; it will not be replayed."
		}
		a.detach()
		a.setStatus(s)
	case "connect-failed":
		a.detach()
		a.setStatus("Could not reach this world. Check the host and port, then reconnect.")
	case "tls-failed":
		a.detach()
		a.setStatus("TLS handshake failed. Check the server certificate and TLS port. No plaintext fallback.")
	}
}
func (a *application) recall(text string) {
	// A deliberate replacement of the composer supersedes any pending clear,
	// even if the recalled text equals the just-sent command.
	a.clearPending = false
	a.cmd("recall %d %s", game, hx(text))
}

// The native bridge applies the rows and an optional focus target together:
// 0 preserves focus; otherwise target is a stable row ID.
func (a *application) snapshot(target uint32, rows []transcriptRow) {
	var b strings.Builder
	fmt.Fprintf(&b, "snapshot %d", target)
	for _, r := range rows {
		appendRow(&b, int(r.id), r.text)
	}
	a.cmd("%s", b.String())
	a.dirty = false
}

func (a *application) navigateBlock(previous bool, origin int) {
	if origin < 0 || uint64(origin) > uint64(^uint32(0)) {
		return
	}
	rows := a.transcript.rows()
	var target uint32
	for _, r := range rows {
		if !r.marker {
			continue
		}
		// Controls lie outside transcript order; for Previous they are at the tail.
		if previous && (origin < firstTranscriptID || r.id < uint32(origin)) {
			target = r.id
		} else if !previous && origin != commandRow && r.id > uint32(origin) {
			target = r.id
			break
		}
	}
	if target == 0 && !previous && origin >= firstTranscriptID {
		target = commandRow
	}
	if target != 0 {
		a.snapshot(target, rows)
	}
}
func (a *application) paint() {
	if a.screen == game && a.dirty {
		a.snapshot(0, a.transcript.rows())
	}
}
func (a *application) back() {
	switch a.screen {
	case game:
		a.detach()
		a.cmd("pop %d 0", game)
		a.screen = details
		a.transcript = transcript{}
		a.history = history{}
	case details:
		a.cmd("pop %d 0", details)
		a.selected = -1
		a.screen = root
	case root:
		a.cmd("home 0")
	}
}
func (a *application) event(e uiEvent) {
	if a.dialog != 0 {
		if e.screen != a.dialog {
			return
		}
		if e.kind == "error" && e.screen >= nameDialog && e.screen <= tlsDialog {
			// Like Bread Hermes, recover from a rejected native form operation
			// without closing the activity or applying the unsaved draft.
			a.editIndex, a.editing = -1, world{}
			a.message("Could not open the world form. Select Add world or Edit world to try again.")
			return
		}
		if e.kind == "closed" || e.screen == tlsDialog && e.kind == "row" && (e.row == tlsCancel || e.row == tlsBack) {
			a.dialog = 0
			if e.screen >= nameDialog && e.screen <= tlsDialog {
				a.editIndex, a.editing = -1, world{}
			}
			if e.screen == tlsDialog && a.screen == details {
				a.back() // The SDK already closed the transport sheet; pop its details parent too.
			}
			return
		}
		if e.kind == "oversize" {
			a.message("Input was too long. Nothing saved.")
			return
		}
		if e.kind == "value" || e.kind == "row" && e.screen == tlsDialog {
			a.dialog = 0
			if e.screen == tlsDialog {
				if e.row != tlsNo && e.row != tlsYes {
					return
				}
				a.editing.TLS = e.row == tlsYes
				ws := append([]world(nil), a.worlds...)
				if a.editIndex < 0 {
					ws = append(ws, a.editing)
				} else {
					ws[a.editIndex] = a.editing
				}
				a.save(ws)
			} else if e.screen == removeDialog {
				ws := append([]world(nil), a.worlds[:a.selected]...)
				ws = append(ws, a.worlds[a.selected+1:]...)
				if err := saveWorlds(a.path, ws); err != nil {
					a.message("Could not remove this world. No changes were applied.")
					return
				}
				a.worlds = ws
				a.back()
				a.home()
			} else {
				a.acceptValue(e)
			}
		}
		return
	}
	if e.screen != a.screen {
		return
	}
	if e.kind == "back" {
		a.back()
		return
	}
	if e.kind == "commit" && a.screen == game && e.row == commandRow {
		a.submit(e.text)
		return
	}
	if a.screen == game && (e.kind == "previous-block" || e.kind == "next-block") {
		a.navigateBlock(e.kind == "previous-block", e.row)
		return
	}
	if e.kind != "row" {
		return
	}
	switch a.screen {
	case root:
		switch {
		case e.row == addWorld:
			if len(a.worlds) == maxWorlds {
				a.message("World list is full (32 worlds)")
			} else {
				a.edit(-1)
			}
		case e.row == closeRow:
			a.back()
		case e.row >= worldStart && e.row-worldStart < len(a.worlds):
			a.selected = e.row - worldStart
			a.screen = details
			a.cmd("push %d 0", details)
			a.detailsRows()
		}
	case details:
		switch e.row {
		case connectRow:
			a.showGame(a.worlds[a.selected])
			a.connect(false)
		case editWorld:
			a.edit(a.selected)
		case removeWorld:
			a.dialog = removeDialog
			a.cmd("ask %d %s", removeDialog, hx("Remove "+a.worlds[a.selected].Name+"?"))
		case detailsBack:
			a.back()
		}
	case game:
		switch e.row {
		case disconnectRow:
			pending := a.pending
			a.detach()
			if pending {
				a.setStatus("Disconnected. Send unconfirmed; it will not be replayed.")
			} else {
				a.setStatus("Disconnected")
			}
		case reconnectRow:
			a.connect(true)
		case previousRow:
			if len(a.history.commands) > 0 {
				a.recall(a.history.previous())
			} else if a.pending {
				a.setStatus("History is not ready until the current send finishes. Try again.")
			}
		case nextRow:
			if a.history.offset > 0 {
				a.recall(a.history.next())
			}
		case gameBack:
			a.back()
		}
	}
}

func parseUI(line string) (uiEvent, bool) {
	parts := strings.Fields(line)
	if len(parts) < 3 || len(parts) > 4 {
		return uiEvent{}, false
	}
	s, e := strconv.Atoi(parts[1])
	r, f := strconv.Atoi(parts[2])
	if e != nil || f != nil {
		return uiEvent{}, false
	}
	result := uiEvent{kind: parts[0], screen: s, row: r}
	if result.kind == "value" || result.kind == "commit" {
		if len(parts) != 4 {
			return uiEvent{}, false
		}
		if parts[3] != "-" {
			data, e := hex.DecodeString(parts[3])
			if e != nil {
				return uiEvent{}, false
			}
			result.text = string(data)
			clear(data)
		}
	} else if len(parts) != 3 {
		return uiEvent{}, false
	}
	return result, true
}
func run(ctx context.Context, input io.Reader, a *application) error {
	events := make(chan uiEvent, 16)
	done := make(chan struct{})
	defer close(done)
	go func() {
		defer close(events)
		s := bufio.NewScanner(input)
		s.Buffer(make([]byte, 4096), 80*1024)
		for s.Scan() {
			if e, ok := parseUI(s.Text()); ok {
				select {
				case events <- e:
				case <-done:
					return
				}
			}
			// As in Bread Hermes, an unrecognized line isn't a native fault.
			// Keep scanning for a valid frame; explicit fault events still stop run.
			clear(s.Bytes())
		}
	}()
	defer a.detach()
	a.home()
	a.cmd("cursor %d 0", root)
	if a.startupNotice != "" {
		a.message(a.startupNotice)
	}
	ticker := time.NewTicker(170 * time.Millisecond)
	defer ticker.Stop()
	for a.err == nil {
		var wire <-chan wireEvent
		if a.connection != nil {
			wire = a.connection.events
		}
		select {
		case <-ctx.Done():
			return nil
		case e, ok := <-events:
			if !ok {
				return nil
			}
			if e.kind == "fault" {
				return errors.New("Native UI stopped responding correctly")
			}
			a.event(e)
		case e, ok := <-wire:
			if ok {
				a.onWire(e)
			} else {
				a.onWire(wireEvent{kind: "closed"})
			}
		case <-ticker.C:
			a.paint()
		}
	}
	return a.err
}

func entry() error {
	path, ws, loadErr := startupWorldStore(runtime.GOOS, runtime.GOARCH, "/opt", os.UserConfigDir)
	if loadErr != nil {
		fmt.Fprintln(os.Stderr, "Bread MUD:", loadErr)
	}
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	ctx, kill := context.WithCancel(context.Background())
	defer kill()
	runCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	child := exec.CommandContext(ctx, filepath.Join(filepath.Dir(exe), "bread-mud-ui"+filepath.Ext(exe)))
	child.Stderr = os.Stderr
	in, e := child.StdoutPipe()
	if e != nil {
		return e
	}
	out, e := child.StdinPipe()
	if e != nil {
		return e
	}
	if e = child.Start(); e != nil {
		return errors.New("Could not start Bread SDK UI")
	}
	a := newApp(out, path, ws)
	if loadErr != nil {
		a.startupNotice = "Saved worlds are unavailable. World changes are disabled."
	}
	e = run(runCtx, in, a)
	out.Close()
	deadline := time.AfterFunc(3*time.Second, kill)
	defer deadline.Stop()
	if childErr := child.Wait(); e == nil {
		e = childErr
	}
	return e
}
func main() {
	if e := entry(); e != nil {
		fmt.Fprintln(os.Stderr, "Bread MUD:", e)
		os.Exit(1)
	}
}

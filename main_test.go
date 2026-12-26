package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testApp(t *testing.T) (*application, *bytes.Buffer) {
	t.Helper()
	var out bytes.Buffer
	a := newApp(&out, filepath.Join(t.TempDir(), "worlds.json"), nil)
	t.Cleanup(a.detach)
	return a, &out
}
func TestFreshRootOrdersWorldsAndSetsNativeCursorWithoutActivating(t *testing.T) {
	for _, tt := range []struct {
		name   string
		worlds []world
		prefix string
	}{
		{"saved", []world{{Name: "First"}, {Name: "Second"}}, " 100 " + hx("First") + " 101 " + hx("Second")},
		{"empty", nil, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a, out := testApp(t)
			a.worlds = tt.worlds
			if err := run(context.Background(), strings.NewReader(""), a); err != nil {
				t.Fatal(err)
			}
			want := "rows 0" + tt.prefix + " 1 " + hx("Add world") + " 2 " + hx("Close") + "\ncursor 0 0\n"
			if out.String() != want || a.screen != root || a.selected != -1 {
				t.Fatalf("wanted initial rows and cursor without activation, got %q", out.String())
			}
		})
	}
}

func TestPortOpensBlankForAddAndPreservesSavedEditValue(t *testing.T) {
	for _, editing := range []bool{false, true} {
		a, out := testApp(t)
		var wantPort string
		if editing {
			a.worlds = []world{{"Saved", "localhost", 7631, true}}
			a.event(uiEvent{"row", root, worldStart, ""})
			a.event(uiEvent{"row", details, editWorld, ""})
			wantPort = "7631"
		} else {
			a.event(uiEvent{"row", root, addWorld, ""})
		}
		a.event(uiEvent{"value", nameDialog, 0, "Changed"})
		out.Reset()
		a.event(uiEvent{"value", hostDialog, 0, "localhost"})
		want := "value 12 " + hx("World port") + " " + hx(wantPort) + "\n"
		if out.String() != want {
			t.Errorf("editing=%t: want %q, got %q", editing, want, out.String())
		}
		for _, invalid := range []string{"", "words", "0", "65536"} {
			out.Reset()
			a.event(uiEvent{"value", portDialog, 0, invalid})
			if a.dialog != portDialog || !strings.HasPrefix(out.String(), "value 12 ") {
				t.Fatalf("editing=%t: invalid port escaped the port prompt: %q", editing, out.String())
			}
			if _, err := os.Stat(a.path); !os.IsNotExist(err) {
				t.Fatalf("invalid port wrote world settings: %v", err)
			}
		}
	}
}

func TestLeaveTransportReturnsToWorldListWithoutSaving(t *testing.T) {
	for _, mode := range []string{"add", "edit"} {
		for _, action := range []struct {
			name  string
			event uiEvent
		}{
			{"cancel", uiEvent{"row", tlsDialog, 3, ""}},
			{"back", uiEvent{"row", tlsDialog, 4, ""}},
			{"native-exit", uiEvent{"closed", tlsDialog, 0, ""}},
		} {
			t.Run(mode+"/"+action.name, func(t *testing.T) {
				a, out := testApp(t)
				saved := world{"Saved", "localhost", 7631, true}
				a.worlds = []world{saved}
				if err := saveWorlds(a.path, a.worlds); err != nil {
					t.Fatal(err)
				}
				if mode == "edit" {
					a.event(uiEvent{"row", root, worldStart, ""})
					a.event(uiEvent{"row", details, editWorld, ""})
				} else {
					a.event(uiEvent{"row", root, addWorld, ""})
				}
				a.event(uiEvent{"value", nameDialog, 0, "Discard this title"})
				a.event(uiEvent{"value", hostDialog, 0, "192.0.2.10"})
				a.event(uiEvent{"value", portDialog, 0, "1234"})
				if a.dialog != tlsDialog {
					t.Fatal("transport prompt not reached")
				}
				out.Reset()
				a.event(action.event)
				want := ""
				if mode == "edit" {
					want = "pop 1 0\n"
				}
				if a.dialog != 0 || a.screen != root || a.editIndex != -1 || a.editing != (world{}) || out.String() != want {
					t.Fatalf("cancel did not discard edits and return to the world list: screen=%d dialog=%d commands=%q", a.screen, a.dialog, out.String())
				}
				loaded, err := loadWorlds(a.path)
				if err != nil || len(loaded) != 1 || loaded[0] != saved || len(a.worlds) != 1 || a.worlds[0] != saved {
					t.Fatalf("cancel modified saved worlds: %v %v", loaded, err)
				}
			})
		}
	}
}

func TestEarlierPromptCancelDiscardsDraftAndKeepsOrigin(t *testing.T) {
	for _, origin := range []int{root, details} {
		for _, stop := range []int{nameDialog, hostDialog, portDialog} {
			a, out := testApp(t)
			if origin == details {
				a.worlds = []world{{"Saved", "localhost", 7631, true}}
				a.event(uiEvent{"row", root, worldStart, ""})
				a.event(uiEvent{"row", details, editWorld, ""})
			} else {
				a.event(uiEvent{"row", root, addWorld, ""})
			}
			if stop >= hostDialog {
				a.event(uiEvent{"value", nameDialog, 0, "Draft"})
			}
			if stop == portDialog {
				a.event(uiEvent{"value", hostDialog, 0, "localhost"})
			}
			if a.dialog != stop {
				t.Fatalf("did not reach prompt %d", stop)
			}
			out.Reset()
			a.event(uiEvent{"closed", stop, 0, ""})
			if a.dialog != 0 || a.screen != origin || a.editIndex != -1 || a.editing != (world{}) || out.Len() != 0 {
				t.Fatalf("cancel from screen %d prompt %d: dialog=%d screen=%d, commands=%q", origin, stop, a.dialog, a.screen, out.String())
			}
			if _, err := os.Stat(a.path); !os.IsNotExist(err) {
				t.Fatalf("cancel wrote world settings: %v", err)
			}
		}
	}
}

func TestNativeWorldWizardAndEditingWritesOnlyEndpoint(t *testing.T) {
	a, out := testApp(t)
	a.home()
	a.event(uiEvent{"row", root, addWorld, ""})
	a.event(uiEvent{"value", nameDialog, 0, "Fixture"})
	a.event(uiEvent{"value", hostDialog, 0, "localhost"})
	a.event(uiEvent{"value", portDialog, 0, "7631"})
	a.event(uiEvent{"row", tlsDialog, tlsYes, ""})
	if len(a.worlds) != 1 || a.worlds[0] != (world{"Fixture", "localhost", 7631, true}) {
		t.Fatalf("worlds=%v", a.worlds)
	}
	a.event(uiEvent{"row", root, worldStart, ""})
	a.event(uiEvent{"row", details, editWorld, ""})
	a.event(uiEvent{"value", nameDialog, 0, "Renamed"})
	a.event(uiEvent{"value", hostDialog, 0, "192.0.2.10"})
	a.event(uiEvent{"value", portDialog, 0, "9999"})
	a.event(uiEvent{"row", tlsDialog, tlsNo, ""})
	got, e := loadWorlds(a.path)
	if e != nil || len(got) != 1 || got[0] != (world{"Renamed", "192.0.2.10", 9999, false}) {
		t.Fatalf("worlds=%v err=%v", got, e)
	}
	if !strings.Contains(out.String(), hx("World hostname or IP")) {
		t.Fatal("missing native host label")
	}
}
func TestLoginUsesCommandAndStaysInSessionWithoutReplay(t *testing.T) {
	a, out := testApp(t)
	l, w := tcpWorld(t)
	a.worlds = []world{w}
	if err := saveWorlds(a.path, a.worlds); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(a.path)
	if err != nil {
		t.Fatal(err)
	}
	a.home()
	a.event(uiEvent{"row", root, worldStart, ""})
	a.event(uiEvent{"row", details, connectRow, ""})
	peer, e := l.Accept()
	if e != nil {
		t.Fatal(e)
	}
	defer peer.Close()
	a.onWire(nextEvent(t, a.connection))
	const login = "connect fixture fixture-secret"
	a.event(uiEvent{"commit", game, commandRow, login})
	peer.SetReadDeadline(time.Now().Add(time.Second))
	b := make([]byte, len(login)+2)
	if _, e = io.ReadFull(peer, b); e != nil || string(b) != login+"\r\n" {
		t.Fatalf("server read %q %v", b, e)
	}
	a.onWire(nextEvent(t, a.connection))
	if got := a.history.commands; len(got) != 1 || got[0] != login {
		t.Fatal("login was not treated as a normal command")
	}
	out.Reset()
	a.event(uiEvent{"row", game, previousRow, ""})
	if out.String() != "recall 2 "+hx(login)+"\n" {
		t.Fatal("login was not recalled from in-memory history")
	}
	a.event(uiEvent{"commit", game, commandRow, "look"})
	b = make([]byte, 6)
	if _, e = io.ReadFull(peer, b); e != nil || string(b) != "look\r\n" {
		t.Fatalf("server read %q %v", b, e)
	}
	a.onWire(nextEvent(t, a.connection))
	if len(a.history.commands) != 2 || a.history.commands[1] != "look" {
		t.Fatal(a.history.commands)
	}
	a.event(uiEvent{"row", game, reconnectRow, ""})
	second, e := l.Accept()
	if e != nil {
		t.Fatal(e)
	}
	defer second.Close()
	a.onWire(nextEvent(t, a.connection))
	second.SetReadDeadline(time.Now().Add(180 * time.Millisecond))
	_, e = second.Read(b)
	if x, ok := e.(net.Error); !ok || !x.Timeout() {
		t.Fatalf("expected no replay, got %v", e)
	}
	rows := a.transcript.rows()
	if len(rows) != 3 || !rows[0].marker || rows[0].text != "Sent: "+login || !rows[1].marker || rows[1].text != "Sent: look" || rows[2].marker || rows[2].text != "Connection restarted" {
		t.Fatalf("unexpected session transcript after reconnect: %#v", rows)
	}
	a.back()
	if len(a.history.commands) != 0 || len(a.transcript.rows()) != 0 {
		t.Fatal("leaving the world screen retained command text")
	}
	after, err := os.ReadFile(a.path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("sending commands changed the on-disk world settings: %v", err)
	}
}

func TestBlankCommandCommitDoesNotSendOrLeaveHistory(t *testing.T) {
	a, out := testApp(t)
	l, w := tcpWorld(t)
	a.worlds = []world{w}
	a.event(uiEvent{"row", root, worldStart, ""})
	a.event(uiEvent{"row", details, connectRow, ""})
	peer, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	a.onWire(nextEvent(t, a.connection))
	out.Reset()
	for _, text := range []string{"", "  "} {
		a.event(uiEvent{"commit", game, commandRow, text})
		if a.pending {
			a.onWire(nextEvent(t, a.connection))
		}
	}
	if len(a.history.commands) != 0 || len(a.transcript.rows()) != 0 || out.Len() != 0 {
		t.Fatal("blank Enter changed history, transcript or UI")
	}
	const command = "look "
	a.event(uiEvent{"commit", game, commandRow, command})
	if err := peer.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, len(command)+2)
	if _, err := io.ReadFull(peer, b); err != nil || string(b) != command+"\r\n" {
		t.Fatalf("first wire command = %q, err = %v", b, err)
	}
	a.onWire(nextEvent(t, a.connection))
	rows := a.transcript.rows()
	if len(rows) != 1 || !rows[0].marker || rows[0].text != "Sent: "+command || len(a.history.commands) != 1 || a.history.commands[0] != command {
		t.Fatal("nonblank command must retain its marker and exact history text")
	}
}

func TestOversizedWorldFieldIsNotSaved(t *testing.T) {
	a, out := testApp(t)
	a.event(uiEvent{"row", root, addWorld, ""})
	out.Reset()
	a.event(uiEvent{"oversize", nameDialog, 0, ""})
	if a.dialog != notice || !strings.Contains(out.String(), hx("Input was too long. Nothing saved.")) || len(a.worlds) != 0 {
		t.Fatal(out.String())
	}
}

func TestOrdinarySendEmitsOnlyConditionalClear(t *testing.T) {
	a, out := testApp(t)
	listener, w := tcpWorld(t)
	a.showGame(w)
	a.connect(false)
	peer, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	a.onWire(nextEvent(t, a.connection))
	if got, want := out.String(), "game 2 0\nstatus 2 "+hx("Connecting to "+w.Name)+"\nstatus 2 "+hx("Connected, not encrypted: "+w.Name)+"\n"; got != want {
		t.Fatalf("connection transitions: got %q, want %q", got, want)
	}
	out.Reset()

	e, ok := parseUI("commit 2 9 206c6f6f6b20")
	if !ok {
		t.Fatal("native commit rejected")
	}
	a.event(e)
	if !a.pending {
		t.Fatal("command was not queued")
	}
	// Hold delivery of the completion to the app until the peer has seen the bytes.
	duringSend := out.String()
	const wire = " look \r\n"
	if err := peer.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, len(wire))
	if _, err := io.ReadFull(peer, b); err != nil || string(b) != wire {
		t.Fatalf("server read %q, want %q: %v", b, wire, err)
	}
	completed := nextEvent(t, a.connection)
	if completed.kind != "sent" {
		t.Fatalf("wire completion: %+v", completed)
	}
	out.Reset()
	a.onWire(completed)
	if duringSend != "" || out.String() != "clear 2 206c6f6f6b20\n" {
		t.Errorf("want quiet submit and only conditional clear on completion; got submit %q, completion %q", duringSend, out.String())
	}
	if a.pending || len(a.history.commands) != 1 || a.history.commands[0] != " look " {
		t.Fatal("completion did not resolve the pending command and record it as entered")
	}

	out.Reset()
	if err := peer.Close(); err != nil {
		t.Fatal(err)
	}
	a.onWire(nextEvent(t, a.connection))
	if got, want := out.String(), "status 2 "+hx("Disconnected. Reconnect manually.")+"\n"; got != want {
		t.Errorf("disconnect: got %q, want %q", got, want)
	}
	out.Reset()
	a.event(e)
	if got, want := out.String(), "status 2 "+hx("Not connected. Nothing sent.")+"\n"; got != want {
		t.Errorf("rejected send: got %q, want %q", got, want)
	}
}

func TestHistoryRecallsAcknowledgedCommandsAfterConsecutiveSocketWrites(t *testing.T) {
	a, out := testApp(t)
	listener, w := tcpWorld(t)
	a.showGame(w)
	a.connect(false)
	peer, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	a.onWire(nextEvent(t, a.connection))
	out.Reset()

	ui := func(frame string) {
		t.Helper()
		e, ok := parseUI(frame)
		if !ok {
			t.Fatalf("invalid fixture UI frame %q", frame)
		}
		a.event(e)
	}
	expect := func(want string) {
		t.Helper()
		if got := out.String(); got != want {
			t.Errorf("Go UI output: got %q, want %q", got, want)
		}
		out.Reset()
	}
	readWrite := func(text string) wireEvent {
		t.Helper()
		if err := peer.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
			t.Fatal(err)
		}
		want := text + "\r\n"
		b := make([]byte, len(want))
		if _, err := io.ReadFull(peer, b); err != nil || string(b) != want {
			t.Fatalf("server read %q, want %q: %v", b, want, err)
		}
		e := nextEvent(t, a.connection)
		if e.kind != "sent" {
			t.Fatalf("expected local write completion, got %+v", e)
		}
		return e
	}

	ui("commit 2 9 6c6f6f6b")
	firstWrite := readWrite("look")
	expect("")
	ui("row 2 6")
	expect("status 2 " + hx("History is not ready until the current send finishes. Try again.") + "\n")
	a.onWire(firstWrite)
	expect("clear 2 6c6f6f6b\n")
	ui("row 2 6")
	expect("recall 2 6c6f6f6b\n")

	ui("commit 2 9 736179206869")
	secondWrite := readWrite("say hi")
	expect("")
	ui("row 2 6")
	expect("recall 2 6c6f6f6b\n") // Already-written history is still available.
	a.onWire(secondWrite)
	expect("") // A late completion must not clear a recalled draft or move focus.

	if got := strings.Join(a.history.commands, "|"); got != "look|say hi" {
		t.Fatalf("stored history: %q", got)
	}
	for _, step := range [...]struct{ frame, response string }{
		{"row 2 6", "recall 2 736179206869\n"},
		{"row 2 6", "recall 2 6c6f6f6b\n"},
		{"row 2 7", "recall 2 736179206869\n"},
		{"row 2 7", "recall 2 -\n"},
	} {
		ui(step.frame)
		expect(step.response)
	}
	if err := peer.SetReadDeadline(time.Now().Add(100 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if n, err := peer.Read(make([]byte, 1)); n != 0 {
		t.Fatal("recall sent a command")
	} else if err, ok := err.(net.Error); !ok || !err.Timeout() {
		t.Fatalf("expected idle peer after recall: %v", err)
	}
}

func TestSecondCommitOfSameTextRemainsAvailableForRetry(t *testing.T) {
	a, out := testApp(t)
	// Control the completion order; the real socket write is covered separately.
	a.showGame(world{Name: "Fixture"})
	a.connection = &link{commands: make(chan []byte, 1), cancel: func() {}}
	a.ready = true
	out.Reset()
	e := uiEvent{"commit", game, commandRow, "look"}
	a.event(e)
	a.event(e)
	a.onWire(wireEvent{kind: "sent"})
	if got, want := out.String(), "status 2 "+hx("A command is still being sent. New input was not sent.")+"\n"; got != want {
		t.Fatalf("newer draft must remain available for retry: got %q, want %q", got, want)
	}
}

func TestRemovedGameActionsAreInert(t *testing.T) {
	a, out := testApp(t)
	a.showGame(world{Name: "Fixture"})
	a.ready = true
	out.Reset()
	for _, row := range []int{2, 5} { // Former Jump to latest and credential action IDs.
		a.event(uiEvent{"row", game, row, ""})
	}
	if out.Len() != 0 || a.dialog != 0 {
		t.Fatalf("removed action still responds: %q", out.String())
	}
}

func TestIncomingTranscriptNeverCommandsCursorOrComposerChange(t *testing.T) {
	a, out := testApp(t)
	a.showGame(world{"Fixture", "localhost", 1234, false})
	out.Reset()
	a.onWire(wireEvent{"text", "Enter command: "})
	a.paint()
	got := out.String()
	if !strings.Contains(got, "snapshot 0 ") || !strings.Contains(got, hx("Enter command: ")) || strings.Contains(got, "cursor") || strings.Contains(got, "setfield") {
		t.Fatalf("unexpected paint: %s", got)
	}
}

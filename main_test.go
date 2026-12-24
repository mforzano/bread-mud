package main

import (
	"bytes"
	"io"
	"net"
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
func TestAppDoesNotReplayAndCredentialPathNeverReachesHistoryOrUI(t *testing.T) {
	a, out := testApp(t)
	l, w := tcpWorld(t)
	a.worlds = []world{w}
	a.home()
	a.event(uiEvent{"row", root, worldStart, ""})
	a.event(uiEvent{"row", details, connectRow, ""})
	peer, e := l.Accept()
	if e != nil {
		t.Fatal(e)
	}
	defer peer.Close()
	a.onWire(nextEvent(t, a.connection))
	a.event(uiEvent{"row", game, credentialRow, ""})
	a.event(uiEvent{"value", credentialDialog, 0, "fixture-secret"})
	peer.SetReadDeadline(time.Now().Add(time.Second))
	b := make([]byte, 16)
	if _, e = io.ReadFull(peer, b); e != nil || string(b) != "fixture-secret\r\n" {
		t.Fatalf("server read %q %v", b, e)
	}
	a.onWire(nextEvent(t, a.connection))
	if len(a.history.commands) > 0 || strings.Contains(out.String(), hx("fixture-secret")) {
		t.Fatal("credential leaked into native history or command output")
	}
	a.event(uiEvent{"commit", game, commandRow, "look"})
	b = make([]byte, 6)
	if _, e = io.ReadFull(peer, b); e != nil || string(b) != "look\r\n" {
		t.Fatalf("server read %q %v", b, e)
	}
	a.onWire(nextEvent(t, a.connection))
	if len(a.history.commands) != 1 || a.history.commands[0] != "look" {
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
	if len(rows) != 2 || !rows[0].marker || rows[0].text != "Sent: look" || rows[1].marker || rows[1].text != "Connection restarted" {
		t.Fatalf("credential or replay marker leaked after reconnect: %#v", rows)
	}
}

func TestOversizedCredentialIsNotSubmittedOrRemembered(t *testing.T) {
	a, out := testApp(t)
	a.showGame(world{"Fixture", "localhost", 23, false})
	out.Reset()
	a.dialog = credentialDialog
	a.event(uiEvent{"oversize", credentialDialog, 0, ""})
	if a.dialog != notice || !strings.Contains(out.String(), hx("Input was too long. Nothing sent or saved.")) || len(a.history.commands) != 0 {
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
	ui("row 2 5")
	if a.dialog != credentialDialog {
		t.Fatal("credential prompt did not open")
	}
	out.Reset()
	ui("value 15 0 " + hx("fixture login"))
	a.onWire(readWrite("fixture login"))
	expect("")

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
	out.Reset()
	a.event(uiEvent{"row", game, jumpRow, ""})
	if !strings.Contains(out.String(), "snapshot 1 ") {
		t.Fatal(out.String())
	}
}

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

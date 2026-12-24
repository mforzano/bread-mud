package main

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestPreviousAndNextBlockUseSentCommandMarkers(t *testing.T) {
	a, out := testApp(t)
	listener, w := tcpWorld(t)
	a.showGame(w)
	a.connect(false)
	peer, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	if err := peer.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	a.onWire(nextEvent(t, a.connection))
	writeServer := func(s string) {
		t.Helper()
		if _, err := io.WriteString(peer, s); err != nil {
			t.Fatal(err)
		}
	}
	drainText := func(s string) {
		t.Helper()
		var got string
		for len(got) < len(s) {
			e := nextEvent(t, a.connection)
			if e.kind != "text" {
				t.Fatalf("expected text: %+v", e)
			}
			got += e.text
			a.onWire(e)
		}
		if got != s {
			t.Fatalf("received %q, want %q", got, s)
		}
	}
	send := func(command, response string) {
		t.Helper()
		a.event(uiEvent{"commit", game, commandRow, command})
		b := make([]byte, len(command)+2)
		if _, err := io.ReadFull(peer, b); err != nil || string(b) != command+"\r\n" {
			t.Fatalf("peer command = %q, %v", b, err)
		}
		writeServer(response)
		e := nextEvent(t, a.connection)
		if e.kind != "sent" {
			t.Fatalf("response cannot overtake send completion: %+v", e)
		}
		a.onWire(e)
		drainText(response)
	}
	writeServer("Prompt: ")
	drainText("Prompt: ")
	send("look", "Room\nExits\n")
	send("north", "Hall\n")

	rows := " 1000 " + hx("Prompt: ") + " 1001 " + hx("Sent: look") + " 1002 " + hx("Room") + " 1003 " + hx("Exits") + " 1004 " + hx("Sent: north") + " 1005 " + hx("Hall")
	for _, step := range []struct{ frame, want string }{
		{"previous-block 2 9", "snapshot 1004" + rows + "\n"},
		{"previous-block 2 1004", "snapshot 1001" + rows + "\n"},
		{"previous-block 2 1002", "snapshot 1001" + rows + "\n"},
		{"previous-block 2 1001", ""},
		{"next-block 2 1000", "snapshot 1001" + rows + "\n"},
		{"next-block 2 1003", "snapshot 1004" + rows + "\n"},
		{"next-block 2 1004", "snapshot 9" + rows + "\n"},
		{"next-block 2 9", ""},
	} {
		out.Reset()
		e, ok := parseUI(step.frame)
		if !ok {
			t.Fatalf("could not parse %q", step.frame)
		}
		a.event(e)
		if got := out.String(); got != step.want {
			t.Errorf("%s: got %q, want %q", step.frame, got, step.want)
		}
	}
}

func blockSnapshot(t *testing.T, a *application, out *bytes.Buffer, origin, want uint32) {
	t.Helper()
	out.Reset()
	a.event(uiEvent{"previous-block", game, int(origin), ""})
	if got := out.String(); want == 0 && got != "" || want != 0 && !strings.HasPrefix(got, fmt.Sprintf("snapshot %d ", want)) {
		t.Fatalf("previous from %d: got %q, want target %d", origin, got, want)
	}
}

func TestBlocksIgnoreCredentialUnsentAndUnconfirmedCommands(t *testing.T) {
	a, out := testApp(t)
	a.showGame(world{Name: "Fixture"})
	a.connection = &link{commands: make(chan []byte, 1), cancel: func() {}}
	a.ready = true
	write := func(text string, secret bool) {
		t.Helper()
		a.submit(text, secret)
		select {
		case frame := <-a.connection.commands:
			clear(frame)
		default:
			t.Fatal("send did not queue")
		}
	}
	write("look", false)
	blockSnapshot(t, a, out, commandRow, 0) // No marker while the send is pending.
	a.onWire(wireEvent{kind: "sent"})
	write("login fixture-credential", true)
	a.onWire(wireEvent{kind: "sent"})
	a.submit("invalid\ncommand", false)
	write("unconfirmed", false)
	a.submit("not-queued", false)
	a.onWire(wireEvent{kind: "send-failed"})
	a.onWire(wireEvent{kind: "sent"}) // A late completion must not create a marker.
	a.onWire(wireEvent{kind: "text", text: "Sent: spoof from server\n"})
	blockSnapshot(t, a, out, commandRow, firstTranscriptID)
	rows := a.transcript.rows()
	if len(rows) != 2 || !rows[0].marker || rows[0].text != "Sent: look" || rows[1].marker {
		t.Fatalf("only the acknowledged ordinary command should be a marker: %#v", rows)
	}
}

func TestBlockSnapshotIncludesPendingTextAndDropsEvictedMarker(t *testing.T) {
	a, out := testApp(t)
	a.showGame(world{Name: "Fixture"})
	a.pending, a.sentCommand = true, "look"
	a.onWire(wireEvent{kind: "sent"})
	a.onWire(wireEvent{kind: "text", text: strings.Repeat("output\n", maxRows-2)})
	a.pending, a.sentCommand = true, "north"
	a.onWire(wireEvent{kind: "sent"})
	latest := uint32(firstTranscriptID + maxRows - 1)
	blockSnapshot(t, a, out, latest, firstTranscriptID)

	// The pending partial output is the 65th row; it evicts the oldest marker
	// even before the timer has delivered an updated native snapshot.
	a.onWire(wireEvent{kind: "text", text: "Newest partial"})
	blockSnapshot(t, a, out, commandRow, latest)
	if !strings.Contains(out.String(), hx("Newest partial")) || strings.Contains(out.String(), hx("Sent: look")) || len(a.transcript.rows()) != maxRows {
		t.Fatalf("navigate with fresh bounded rows: %s", out.String())
	}
	blockSnapshot(t, a, out, latest, 0)
}

func TestCommandMarkerIsOneBoundedRowWithUTF8AndNoLineSeparators(t *testing.T) {
	var b transcript
	b.add("Prompt \xc3")
	b.markCommand("look\u2028" + strings.Repeat("∑", maxRowBytes))
	b.add("\xa9 after\n")
	rows := b.rows()
	if len(rows) != 3 || rows[0].text != "Prompt " || rows[2].text != "é after" || !rows[1].marker {
		t.Fatalf("marker split a prompt or corrupted UTF-8 output: %#v", rows)
	}
	m := rows[1].text
	if len(m) > maxRowBytes || !utf8.ValidString(m) || !strings.HasPrefix(m, "Sent: look ∑") || strings.ContainsRune(m, '\u2028') {
		t.Fatalf("invalid marker: %q", m)
	}
}

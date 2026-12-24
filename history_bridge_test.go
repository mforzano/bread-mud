package main

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestNativeHistoryKeyRoundTrip(t *testing.T) {
	fixture := os.Getenv("BREAD_MUD_UI_FIXTURE")
	if fixture == "" {
		t.Skip("set BREAD_MUD_UI_FIXTURE to the built native/ui_test.c fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, fixture, "--history-keys")
	stderr := new(bytes.Buffer)
	child.Stderr = stderr
	fromC, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	toC, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	defer func() {
		if !waited {
			cancel()
			_ = child.Wait()
		}
		if t.Failed() && stderr.Len() > 0 {
			t.Log(stderr.String())
		}
	}()
	in := bufio.NewScanner(fromC)
	wantLine := func(want string) {
		t.Helper()
		if !in.Scan() || in.Text() != want {
			t.Fatalf("C frame: got %q, want %q (scan error %v)", in.Text(), want, in.Err())
		}
	}
	a, out := testApp(t)
	a.showGame(world{Name: "Fixture"})
	a.ready = true
	a.connection = &link{commands: make(chan []byte, 1), cancel: func() {}}
	out.Reset()
	for _, frame := range []string{"row 2 7", "row 2 6"} {
		wantLine(frame)
		e, ok := parseUI(in.Text())
		if !ok {
			t.Fatalf("invalid C frame: %q", in.Text())
		}
		a.event(e)
		if out.Len() != 0 {
			t.Fatalf("unavailable history changed the UI: %q", out.String())
		}
	}
	wantLine("history-fixture-ready")
	a.history.remember("look")
	a.history.remember("say hi")
	for _, step := range []struct{ frame, text string }{
		{"row 2 6", "say hi"}, {"row 2 6", "look"},
		{"row 2 7", "say hi"}, {"row 2 7", ""},
		{"row 2 6", "say hi"}, {"row 2 7", ""},
	} {
		wantLine(step.frame)
		e, ok := parseUI(in.Text())
		if !ok {
			t.Fatalf("invalid C frame: %q", in.Text())
		}
		a.event(e)
		if want := "recall 2 " + hx(step.text) + "\n"; out.String() != want {
			t.Fatalf("Go frame: got %q, want %q", out.String(), want)
		}
		if _, err := io.Copy(toC, out); err != nil {
			t.Fatal(err)
		}
	}
	wantLine("history-fixture-passed")
	if in.Scan() || in.Err() != nil {
		t.Fatalf("unexpected fixture output: %q (%v)", in.Text(), in.Err())
	}
	err = child.Wait()
	waited = true
	if err != nil {
		t.Fatal(err)
	}
	select {
	case data := <-a.connection.commands:
		t.Fatalf("recall wrote to transport: %q", data)
	default:
	}
}

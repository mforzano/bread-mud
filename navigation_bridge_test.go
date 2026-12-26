package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNativeBackCloseAndReopenRoundTrip(t *testing.T) {
	fixture := os.Getenv("BREAD_MUD_UI_FIXTURE")
	if fixture == "" {
		t.Skip("set BREAD_MUD_UI_FIXTURE to the built native/ui_test.c fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "worlds.json")
	saved := []world{{Name: "Saved", Host: "localhost", Port: 7631, TLS: true}}
	if err := saveWorlds(path, saved); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	child := exec.CommandContext(ctx, fixture, "--navigation")
	var stderr bytes.Buffer
	child.Stderr = &stderr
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

	a := newApp(toC, path, saved)
	runErr := run(ctx, fromC, a)
	_ = toC.Close()
	if err := child.Wait(); err != nil || runErr != nil || strings.TrimSpace(stderr.String()) != "navigation-fixture-passed" {
		t.Fatalf("Go run: %v; C fixture: %v\n%s", runErr, err, &stderr)
	}
	if a.screen != root || a.dialog != 0 || a.selected != -1 || a.active != (world{}) {
		t.Fatalf("navigation did not leave an idle resumable root")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("navigation changed saved worlds: %v", err)
	}
}

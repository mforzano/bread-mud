package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestWorldStoreRoundTripEdit(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bread-mud", "worlds.json")
	if ws, e := loadWorlds(p); e != nil || len(ws) != 0 {
		t.Fatalf("empty %v %v", ws, e)
	}
	ws := []world{{"Plain test", "example.test", 7777, false}, {"TLS test", "2001:db8::1", 1234, true}}
	if e := saveWorlds(p, ws); e != nil {
		t.Fatal(e)
	}
	ws[0] = world{"Edited world", "world.example.test", 9999, true}
	if e := saveWorlds(p, ws); e != nil {
		t.Fatal(e)
	}
	got, e := loadWorlds(p)
	if e != nil || !reflect.DeepEqual(got, ws) {
		t.Fatalf("saved %v %v", got, e)
	}
	if e := saveWorlds(p, []world{{"bad", "user:secret@host", 0, false}}); e == nil {
		t.Fatal("saved invalid data")
	}
	got, e = loadWorlds(p)
	if e != nil || !reflect.DeepEqual(got, ws) {
		t.Fatal("replaced good state")
	}
}
func TestWorldStoreRejectsUnknownFieldsAndOverlongInput(t *testing.T) {
	p := filepath.Join(t.TempDir(), "worlds.json")
	for _, s := range []string{`[{"name":"Test","host":"example.test","port":1234,"tls":false,"password":"not accepted"}]`, `[] []`, strings.Repeat(" ", 1<<18)} {
		if e := os.WriteFile(p, []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
		if _, e := loadWorlds(p); e == nil {
			t.Fatal("loaded unexpected file content")
		}
	}
}
func TestWorldValidationAcceptsHostsNotURLs(t *testing.T) {
	for _, h := range []string{"mud.example.test", "localhost", "a-b.EXAMPLE.test.", "127.0.0.1", "2001:db8::1"} {
		if e := validateWorld(world{"Test", h, 23, false}); e != nil {
			t.Fatalf("%s: %v", h, e)
		}
	}
	for _, h := range []string{"https://mud.example.test", "mud.example.test:23", "evil\x1b[0m", "internal world", "user@world", "[::1]", "-no", "no..test"} {
		if e := validateWorld(world{"Test", h, 23, true}); e == nil {
			t.Fatalf("accepted %q", h)
		}
	}
}

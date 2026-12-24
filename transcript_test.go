package main

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTranscriptShowsUnterminatedPromptAndPreservesIdentity(t *testing.T) {
	var b transcript
	b.add("Bannér\nPass\xc3")
	first := b.rows()
	if len(first) != 2 || first[0].text != "Bannér" || first[1].text != "Pass" {
		t.Fatalf("before=%v", first)
	}
	b.add("\xa9: ")
	live := b.rows()
	if live[1].id != first[1].id || live[1].text != "Passé: " {
		t.Fatalf("live=%v", live)
	}
	b.add("\nNew event\n")
	latest := b.rows()
	if latest[1] != live[1] || latest[2].text != "New event" {
		t.Fatalf("latest=%v", latest)
	}
}
func TestTranscriptBoundsLongLinesAndRetainsLatestRows(t *testing.T) {
	var b transcript
	b.add(strings.Repeat("界", 20000) + "\n")
	for i := 0; i < maxRows+20; i++ {
		b.add(fmt.Sprintf("Line %d\n", i))
	}
	got := b.rows()
	if len(got) != maxRows || got[0].text != "Line 20" || got[len(got)-1].text != fmt.Sprintf("Line %d", maxRows+19) {
		t.Fatalf("count=%d first=%v last=%v", len(got), got[0], got[len(got)-1])
	}
	b.add(strings.Repeat("界", 20000))
	for _, r := range b.rows() {
		if len(r.text) > maxRowBytes || !utf8.ValidString(r.text) {
			t.Fatalf("invalid row len=%d", len(r.text))
		}
	}
}
func TestHistoryOnlyAcceptsManualNonCredentialCommands(t *testing.T) {
	var h history
	h.remember("look", false)
	h.remember("test-password", true)
	h.remember("  say hi ", false)
	h.remember("", false)
	if got := h.previous(); got != "  say hi " {
		t.Fatal(got)
	}
	if got := h.previous(); got != "look" {
		t.Fatal(got)
	}
	if got := h.previous(); got != "look" {
		t.Fatal(got)
	}
	if got := h.next(); got != "  say hi " {
		t.Fatal(got)
	}
	if got := h.next(); got != "" {
		t.Fatal(got)
	}
	for i := 0; i < 100; i++ {
		h.remember(fmt.Sprint(i), false)
	}
	if len(h.commands) != maxHistory {
		t.Fatal(len(h.commands))
	}
}

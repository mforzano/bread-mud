package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestFragmentedTelnetANSIAndPrompt(t *testing.T) {
	var d decoder
	wire := []byte("One\r\n\x1b[31mred\x1b[0m \xc3\xa9\x1b]52;hidden\x1b\\\xff\xfb\x01\xff\xfb\x01\xff\xfd\x03\xff\xfb\x03\xff\xfd\x18\xff\xfa\x18\xff\xffx\xff\xf0\r\x00Prompt: \xff\xf9")
	var text, reply []byte
	for _, b := range wire {
		a, r := d.feed([]byte{b})
		text = append(text, a...)
		reply = append(reply, r...)
	}
	if string(text) != "One\nred é\nPrompt: " {
		t.Fatalf("text=%q", text)
	}
	if want := []byte{255, 253, 1, 255, 251, 3, 255, 253, 3, 255, 252, 24}; !bytes.Equal(reply, want) {
		t.Fatalf("reply=%v", reply)
	}
	if !d.remoteEcho() {
		t.Fatal("WILL ECHO was not tracked")
	}
	d.feed([]byte{255, 252, 1})
	if d.remoteEcho() {
		t.Fatal("WONT ECHO ignored")
	}
}

func TestOversizedSubnegotiationAndTerminalStringsAreDiscarded(t *testing.T) {
	var d decoder
	text, _ := d.feed([]byte("\xff\xfa\x18" + strings.Repeat("z", 1<<20) + "\xff\xf0\x1bP" + strings.Repeat("q", 1<<20) + "\x1b\\end"))
	if string(text) != "end" {
		t.Fatalf("text length=%d", len(text))
	}
}

func TestCommandFramesWithoutTrimmingOrSplitting(t *testing.T) {
	for _, s := range []string{"say a;b ", "", "  look"} {
		b, err := frameCommand(s)
		if err != nil || string(b) != s+"\r\n" {
			t.Fatalf("wire=%q error=%v", b, err)
		}
	}
	for _, s := range []string{"a\nb", "a\rb", "x\x00", "\xff", strings.Repeat("a", 4097)} {
		if _, err := frameCommand(s); err == nil {
			t.Fatal("accepted invalid input")
		}
	}
}

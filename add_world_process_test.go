package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestAddWorldSurvivesNonProtocolLine(t *testing.T) {
	var out bytes.Buffer
	a := newApp(&out, "", nil)
	// A separate non-protocol line must not stop the scanner before a valid tap.
	if err := run(context.Background(), strings.NewReader("fixture SDK diagnostic\nrow 0 1\n"), a); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "value 10 ") {
		t.Fatal("Add world did not open the name prompt")
	}
}

func TestAddWorldCanBeSelectedAfterNativeRejection(t *testing.T) {
	var out bytes.Buffer
	a := newApp(&out, "", nil)
	if err := run(context.Background(), strings.NewReader("row 0 1\nerror 10 0\nclosed 16 0\nrow 0 1\n"), a); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), "value 10 ") != 2 || !strings.Contains(out.String(), "message 16 ") {
		t.Fatal("native rejection must show a notice and allow a fresh Add world")
	}
}

func TestExplicitNativeFaultRemainsFatal(t *testing.T) {
	var out bytes.Buffer
	a := newApp(&out, "", nil)
	if err := run(context.Background(), strings.NewReader("fault 0 0\nrow 0 1\n"), a); err == nil || strings.Contains(out.String(), "value 10 ") {
		t.Fatal("an explicit bridge fault must remain fatal")
	}
}

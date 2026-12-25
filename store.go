package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxWorlds = 32
const maxWorldFile = 128 * 1024

func validateWorld(w world) error {
	if strings.TrimSpace(w.Name) == "" || len(w.Name) > 128 || !utf8.ValidString(w.Name) || strings.ContainsFunc(w.Name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) {
		return errors.New("Enter a world name of up to 128 UTF-8 bytes")
	}
	if w.Port < 1 || w.Port > 65535 {
		return errors.New("Enter a port from 1 through 65535")
	}
	if net.ParseIP(w.Host) != nil {
		return nil
	}
	host := strings.TrimSuffix(w.Host, ".")
	invalid := errors.New("Enter a DNS hostname or IP address without a URL, brackets, or port")
	if len(host) == 0 || len(host) > 253 {
		return invalid
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return invalid
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
				return invalid
			}
		}
	}
	return nil
}

func validateWorlds(ws []world) error {
	if len(ws) > maxWorlds {
		return errors.New("World list is full (32 worlds)")
	}
	for _, w := range ws {
		if e := validateWorld(w); e != nil {
			return e
		}
	}
	return nil
}

func loadWorlds(path string) ([]world, error) {
	f, e := os.Open(path)
	if os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, maxWorldFile+1))
	if e != nil {
		return nil, e
	}
	if len(b) > maxWorldFile {
		return nil, errors.New("World file is too large")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	var ws []world
	if e = d.Decode(&ws); e != nil {
		return nil, e
	}
	if d.Decode(new(any)) != io.EOF {
		return nil, errors.New("Extra data in world file")
	}
	return ws, validateWorlds(ws)
}

// Only the world schema reaches storage. Commands, transcripts, credentials,
// and connection state have no disk representation.
func saveWorlds(path string, ws []world) error {
	return writeWorlds(path, ws, os.Rename)
}

func writeWorlds(path string, ws []world, install func(string, string) error) error {
	if path == "" {
		return errors.New("World storage is unavailable")
	}
	if e := validateWorlds(ws); e != nil {
		return e
	}
	dir := filepath.Dir(path)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, "worlds-*.tmp")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	d := json.NewEncoder(f)
	d.SetIndent("", "  ")
	e = d.Encode(ws)
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return install(f.Name(), path)
}

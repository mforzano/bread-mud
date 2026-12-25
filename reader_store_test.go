package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func readerStoreFixture(t *testing.T) (opt, legacy, destination string, worlds []world) {
	t.Helper()
	root := t.TempDir()
	opt = filepath.Join(root, "opt")
	if err := os.MkdirAll(filepath.Join(opt, "bin"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(opt, "bin", "opkg"), nil, 0755); err != nil {
		t.Fatal(err)
	}
	legacy = filepath.Join(root, "config", "bread-mud", "worlds.json")
	destination = filepath.Join(opt, "var", "lib", "bread-mud", "worlds.json")
	worlds = []world{{Name: "Test", Host: "mud.example.org", Port: 4000, TLS: true}}
	return
}

func TestReaderStoreMigratesWorlds(t *testing.T) {
	opt, legacy, destination, worlds := readerStoreFixture(t)
	if err := saveWorlds(legacy, worlds); err != nil {
		t.Fatal(err)
	}
	path, err := prepareReaderStore(opt, legacy)
	if err != nil || path != destination {
		t.Fatalf("prepareReaderStore: path=%q err=%v", path, err)
	}
	for _, p := range []string{destination, legacy} {
		got, err := loadWorlds(p)
		if err != nil || !reflect.DeepEqual(got, worlds) {
			t.Fatalf("load %s: got %v, %v", p, got, err)
		}
	}
	if runtime.GOOS != "windows" {
		for p, mode := range map[string]os.FileMode{destination: 0600, filepath.Dir(destination): 0700} {
			info, err := os.Stat(p)
			if err != nil || info.Mode().Perm() != mode {
				t.Fatalf("expected private mode %o on %s, got %v, %v", mode, p, info, err)
			}
		}
	}
}

func TestReaderStoreNeverReimportsLegacy(t *testing.T) {
	for _, first := range []string{"migration", "fresh", "conflict"} {
		t.Run(first, func(t *testing.T) {
			opt, legacy, destination, worlds := readerStoreFixture(t)
			if first != "fresh" {
				if err := saveWorlds(legacy, worlds); err != nil {
					t.Fatal(err)
				}
			}
			if first == "conflict" {
				if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(destination, []byte("[ ]\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := prepareReaderStore(opt, legacy); err != nil {
				t.Fatal(err)
			}
			if first == "conflict" {
				if got, err := os.ReadFile(destination); err != nil || !bytes.Equal(got, []byte("[ ]\n")) {
					t.Fatalf("the pre-existing destination was changed: %q, %v", got, err)
				}
			}
			// A rollback uses the original file. Edits made by that release
			// must not be imported when the persistent store is used again.
			worlds[0].Name = "Edited on old release"
			if err := saveWorlds(legacy, worlds); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(destination); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if _, err := prepareReaderStore(opt, legacy); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(destination); !os.IsNotExist(err) {
				t.Fatalf("legacy was reimported after first successful launch: %v", err)
			}
			if runtime.GOOS != "windows" {
				info, err := os.Stat(filepath.Join(filepath.Dir(destination), ".legacy-worlds-migrated"))
				if err != nil || info.Mode().Perm() != 0600 {
					t.Fatalf("expected private migration marker, got %v, %v", info, err)
				}
			}
		})
	}
}

func TestStartupWorldStoreSelectsReaderOrHost(t *testing.T) {
	opt, legacy, destination, worlds := readerStoreFixture(t)
	configDir := func() (string, error) { return filepath.Dir(filepath.Dir(legacy)), nil }
	if err := saveWorlds(legacy, worlds); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []struct{ goos, arch, want string }{
		{"windows", "amd64", legacy},
		{"linux", "amd64", legacy},
		{"linux", "arm", destination},
	} {
		got, stored, err := startupWorldStore(mode.goos, mode.arch, opt, configDir)
		if err != nil || got != mode.want || !reflect.DeepEqual(stored, worlds) {
			t.Fatalf("%s/%s: got %q, %v, %v", mode.goos, mode.arch, got, stored, err)
		}
	}
	stockOpt := t.TempDir()
	got, stored, err := startupWorldStore("linux", "arm", stockOpt, configDir)
	if got != "" || len(stored) != 0 || err == nil || !strings.Contains(err.Error(), "Entware") {
		t.Fatalf("unavailable Entware must fail without a fallback: %q, %v, %v", got, stored, err)
	}
	if entries, err := os.ReadDir(stockOpt); err != nil || len(entries) != 0 {
		t.Fatalf("stock firmware /opt was modified: %v, %v", entries, err)
	}
}

func TestReaderStoreRejectsMalformedLegacyAndRetries(t *testing.T) {
	opt, legacy, destination, worlds := readerStoreFixture(t)
	if err := os.MkdirAll(filepath.Dir(legacy), 0700); err != nil {
		t.Fatal(err)
	}
	const broken = `[{"unexpected":true}]`
	if err := os.WriteFile(legacy, []byte(broken), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareReaderStore(opt, legacy); err == nil || !strings.Contains(err.Error(), "legacy saved worlds") {
		t.Fatalf("malformed source should stop migration: %v", err)
	}
	if got, err := os.ReadFile(legacy); err != nil || string(got) != broken {
		t.Fatalf("malformed source was changed: %q, %v", got, err)
	}
	if entries, err := os.ReadDir(filepath.Dir(destination)); err != nil || len(entries) != 0 {
		t.Fatalf("failed migration left a published file: %v, %v", entries, err)
	}
	if err := saveWorlds(legacy, worlds); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareReaderStore(opt, legacy); err != nil {
		t.Fatal(err)
	}
	if got, err := loadWorlds(destination); err != nil || !reflect.DeepEqual(got, worlds) {
		t.Fatalf("repaired source was not retried: %v, %v", got, err)
	}
}

func TestReaderStoreRejectsBlockedStatePath(t *testing.T) {
	opt, legacy, destination, worlds := readerStoreFixture(t)
	if err := saveWorlds(legacy, worlds); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(destination, 0700); err != nil {
		t.Fatal(err)
	}
	if path, err := prepareReaderStore(opt, legacy); path != "" || err == nil {
		t.Fatalf("occupied path should stop migration: %q, %v", path, err)
	}
	if info, err := os.Stat(destination); err != nil || !info.IsDir() {
		t.Fatalf("occupied path was replaced: %v, %v", info, err)
	}
}

func TestReaderStoreRefusesRedirectedStateParent(t *testing.T) {
	opt, legacy, _, worlds := readerStoreFixture(t)
	if err := saveWorlds(legacy, worlds); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	redirect := filepath.Join(opt, "var")
	if runtime.GOOS == "windows" {
		// A junction does not require Windows' symlink privilege.
		if out, err := exec.Command("cmd.exe", "/d", "/c", "mklink", "/J", redirect, outside).CombinedOutput(); err != nil {
			t.Fatalf("create redirected parent: %v: %s", err, out)
		}
	} else if err := os.Symlink(outside, redirect); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(redirect) })
	if path, err := prepareReaderStore(opt, legacy); path != "" || err == nil {
		t.Fatalf("redirected state parent should be refused: %q, %v", path, err)
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Fatalf("redirected state parent was modified: %v, %v", entries, err)
	}
}

func TestUnavailableStoreShowsNativeNoticeAndDisablesSaving(t *testing.T) {
	var out bytes.Buffer
	a := newApp(&out, "", nil)
	a.startupNotice = "Saved worlds are unavailable. World changes are disabled."
	if err := run(context.Background(), strings.NewReader(""), a); err != nil {
		t.Fatal(err)
	}
	if root := strings.Index(out.String(), "cursor 0 0\n"); root < 0 ||
		!strings.Contains(out.String()[root:], "\nmessage 16 "+hx(a.startupNotice)+"\n") {
		t.Fatalf("storage notice must follow startup focus: %q", out.String())
	}
	a.save([]world{{Name: "Test", Host: "mud.example.org", Port: 4000}})
	if len(a.worlds) != 0 || !strings.Contains(out.String(), hx("Could not save the world list. No changes were applied.")) {
		t.Fatal("unavailable store appeared to save a world")
	}
}

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

const migrationMarker = ".legacy-worlds-migrated"

func startupWorldStore(goos, arch, opt string, userConfigDir func() (string, error)) (string, []world, error) {
	dir, configErr := userConfigDir()
	path := ""
	if configErr == nil {
		path = filepath.Join(dir, "bread-mud", "worlds.json")
	}
	if goos == "linux" && arch == "arm" { // packaged Leaven reader target
		var err error
		path, err = prepareReaderStore(opt, path)
		if err != nil {
			return "", nil, fmt.Errorf("prepare reader storage at /opt/var/lib/bread-mud: %w", err)
		}
	} else if configErr != nil {
		return "", nil, configErr
	}
	worlds, err := loadWorlds(path)
	if err != nil {
		return "", nil, fmt.Errorf("read saved worlds: %w", err)
	}
	return path, worlds, nil
}

// Leaven provides /opt on Entware storage. Never create /opt or treat the
// stock firmware's empty /opt as persistent storage.
func prepareReaderStore(opt, legacy string) (string, error) {
	if info, err := os.Stat(filepath.Join(opt, "bin", "opkg")); err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("Entware not available at %s", opt)
	}
	// /opt itself may be a Leaven-managed symlink to the data partition.
	// Do not follow any further redirection out of that directory tree.
	dir := opt
	for _, name := range []string{"var", "lib", "bread-mud"} {
		dir = filepath.Join(dir, name)
		private := name == "bread-mud"
		mode := os.FileMode(0755)
		if private {
			mode = 0700
		}
		if err := os.Mkdir(dir, mode); err != nil && !os.IsExist(err) {
			return "", err
		}
		info, err := os.Lstat(dir)
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", fmt.Errorf("not a state directory: %s", dir)
		}
		if private && runtime.GOOS != "windows" && info.Mode().Perm() != mode {
			return "", fmt.Errorf("expected a private state directory at %s", dir)
		}
	}

	path := filepath.Join(dir, "worlds.json")
	present, err := regularFileExists(path)
	if err != nil {
		return "", err
	}
	marker := filepath.Join(dir, migrationMarker)
	migrated, err := regularFileExists(marker)
	if err != nil {
		return "", err
	}
	if migrated {
		// A read-only Entware mount can still serve existing worlds. Detect
		// unavailable writes now rather than at the first Add or Edit.
		f, err := os.CreateTemp(dir, ".write-check-*")
		if err != nil {
			return "", err
		}
		closeErr := f.Close()
		if err := os.Remove(f.Name()); err != nil {
			return "", err
		}
		return path, closeErr
	}
	if !present && legacy != "" {
		legacyExists, err := regularFileExists(legacy)
		if err != nil {
			return "", err
		}
		if legacyExists {
			worlds, err := loadWorlds(legacy)
			if err != nil {
				return "", fmt.Errorf("read legacy saved worlds: %w", err)
			}
			// The staged file is already synced. Link it into place atomically
			// without replacing a destination created by another launch.
			if err := writeWorlds(path, worlds, os.Link); err != nil && !os.IsExist(err) {
				return "", err
			}
		}
	}
	// Make the copied directory entry durable before recording completion.
	// A restart between these operations will keep the existing destination.
	if err := syncStateDir(dir); err != nil {
		return "", err
	}
	f, err := os.OpenFile(marker, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err == nil {
		err = f.Close()
	} else if os.IsExist(err) {
		_, err = regularFileExists(marker)
	}
	if err != nil {
		return "", err
	}
	if err := syncStateDir(dir); err != nil {
		return "", err
	}
	return path, nil
}

func syncStateDir(dir string) error {
	if runtime.GOOS != "linux" {
		return nil // only the Linux reader uses this store outside tests
	}
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

func regularFileExists(path string) (bool, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("not a regular file: %s", path)
	}
	return true, nil
}

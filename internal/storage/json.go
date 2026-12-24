package storage

import (
	"encoding/json"
	"errors"
	"hash/fnv"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// JSONStore replaces a complete JSON document using a temporary file in the same directory.
type JSONStore struct{ Dir string }

// Striped locks serialize replacement with readers of the same path on Windows.
var documentLocks [64]sync.RWMutex

func documentLock(path string) *sync.RWMutex {
	absolute, err := filepath.Abs(path)
	if err == nil {
		path = absolute
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(strings.ToLower(path)))
	return &documentLocks[hash.Sum32()%uint32(len(documentLocks))]
}

func (s JSONStore) path(name string) (string, error) {
	if name == "." || name == "" || filepath.Base(name) != name || filepath.IsAbs(name) {
		return "", errors.New("invalid storage name")
	}
	return filepath.Join(s.Dir, name), nil
}

func (s JSONStore) Load(name string, target any) error {
	path, err := s.path(name)
	if err != nil {
		return err
	}
	lock := documentLock(path)
	lock.RLock()
	defer lock.RUnlock()
	data, err := readFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if info, dirErr := os.Stat(s.Dir); dirErr == nil && !info.IsDir() {
			return errors.New("storage path is not a directory")
		}
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

func (s JSONStore) Save(name string, value any) error {
	path, err := s.path(name)
	if err != nil {
		return err
	}
	lock := documentLock(path)
	lock.Lock()
	defer lock.Unlock()
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(s.Dir, ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(data)
	if writeErr == nil {
		writeErr = f.Sync()
	}
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

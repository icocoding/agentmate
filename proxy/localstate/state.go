package localstate

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

type Dir struct {
	Path string
	lock *os.File
}

func Open(path string) (*Dir, error) {
	if err := os.MkdirAll(path, 0700); err != nil {
		return nil, err
	}
	if err := CheckPrivateDir(path); err != nil {
		return nil, err
	}
	lock, err := openLocal(filepath.Join(path, "lock"), os.O_CREATE|os.O_RDWR)
	if err != nil {
		return nil, err
	}
	if !privateLocal(lock, false) {
		_ = lock.Close()
		return nil, errors.New("connector lock file must be private")
	}
	if err := lockLocal(lock); err != nil {
		_ = lock.Close()
		return nil, errors.New("another connector command is using this state directory")
	}
	return &Dir{Path: path, lock: lock}, nil
}

// CheckPrivateDir verifies an existing state directory without taking its lock.
func CheckPrivateDir(path string) error {
	dir, err := openLocal(path, os.O_RDONLY)
	if err != nil {
		return err
	}
	defer dir.Close()
	if !privateLocal(dir, true) {
		return errors.New("state directory must belong to the current user and be private")
	}
	return nil
}

func (s *Dir) Close() { _ = s.lock.Close() }

func Read(path string, limit int64) ([]byte, error) {
	file, err := openLocal(path, os.O_RDONLY)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if !privateLocal(file, false) {
		return nil, errors.New("private state file must be a regular, private file owned by the current user")
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("private state file too large")
	}
	return data, nil
}

func (s *Dir) Save(name string, value any) error {
	return SaveFile(filepath.Join(s.Path, name), value)
}

// SaveFile replaces a private JSON file using a temporary file in the same directory.
func SaveFile(path string, value any) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".state-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if !privateLocal(tmp, false) {
		return errors.New("temporary state file must be private")
	}
	if err := json.NewEncoder(tmp).Encode(value); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return replaceLocal(tmp.Name(), path)
}

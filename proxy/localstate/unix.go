//go:build !windows

package localstate

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

func openLocal(path string, flags int) (*os.File, error) {
	return os.OpenFile(path, flags|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
}

func privateLocal(file *os.File, directory bool) bool {
	info, err := file.Stat()
	if err != nil || info.Mode().Perm()&0077 != 0 {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == uint32(os.Geteuid()) &&
		((directory && info.IsDir()) || (!directory && info.Mode().IsRegular()))
}

func lockLocal(file *os.File) error {
	return syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
}

func replaceLocal(from, to string) error {
	if err := os.Rename(from, to); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(to))
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := dir.Sync(); err != nil {
		return fmt.Errorf("sync local state directory: %w", err)
	}
	return nil
}

//go:build unix

package thunderbird

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// lock takes the lock that Thunderbird itself holds while it runs.
func lock(dir string) (release func() error, err error) {
	f, err := os.OpenFile(filepath.Join(dir, ".parentlock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	err = syscall.FcntlFlock(f.Fd(), syscall.F_SETLK, &syscall.Flock_t{Type: syscall.F_WRLCK})
	if err == nil {
		return f.Close, nil // closing the file releases the lock
	}
	f.Close()
	if errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.EACCES) {
		return nil, ErrOpen
	}
	return nil, err
}

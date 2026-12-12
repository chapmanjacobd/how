package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const cacheLockPollInterval = 10 * time.Millisecond

var errCacheLockReleased = errors.New("cache initialization lock already released")

type cacheLock struct {
	file *os.File
	path string

	mu       sync.Mutex
	released bool
}

func acquireCacheLock(ctx context.Context, path string) (*cacheLock, error) {
	return acquireCacheLockWithWaitHook(ctx, path, nil)
}

// The lock is held by the open file descriptor rather than by the directory
// entry. An abandoned lock file is therefore harmless: the operating system
// releases its lock when the owning process exits.
func acquireCacheLockWithWaitHook(ctx context.Context, path string, waitHook func()) (*cacheLock, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create cache lock directory: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open cache lock %q: %w", path, err)
	}

	for {
		err := tryLockFile(file)
		if err == nil {
			return &cacheLock{file: file, path: path}, nil
		}
		if !isLockBusy(err) {
			_ = file.Close()
			return nil, fmt.Errorf("acquire cache lock %q: %w", path, err)
		}
		if waitHook != nil {
			waitHook()
		}

		timer := time.NewTimer(cacheLockPollInterval)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			_ = file.Close()
			return nil, fmt.Errorf("wait for cache lock %q: %w", path, ctx.Err())
		case <-timer.C:
		}
	}
}

func (l *cacheLock) Unlock() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	if l.released {
		l.mu.Unlock()
		return errCacheLockReleased
	}
	l.released = true
	l.mu.Unlock()

	unlockErr := unlockFile(l.file)
	closeErr := l.file.Close()
	if unlockErr == nil && closeErr == nil {
		return nil
	}
	return fmt.Errorf(
		"release cache lock %q: %w",
		l.path,
		errors.Join(unlockErr, closeErr),
	)
}

func withInitializationLock[T any](
	ctx context.Context,
	path string,
	cached func() (T, bool),
	initialize func() (T, error),
) (value T, err error) {
	if value, ok := cached(); ok {
		return value, nil
	}

	lock, err := acquireCacheLock(ctx, path)
	if err != nil {
		return value, err
	}
	defer func() {
		if unlockErr := lock.Unlock(); unlockErr != nil {
			if err == nil {
				var zero T
				value = zero
				err = unlockErr
			} else {
				err = errors.Join(err, unlockErr)
			}
		}
	}()

	if value, ok := cached(); ok {
		return value, nil
	}
	return initialize()
}

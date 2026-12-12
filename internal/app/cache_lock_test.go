package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func TestCacheLockContendsAndReleases(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache", "init.lock")
	first, err := acquireCacheLock(context.Background(), path)
	if err != nil {
		t.Fatalf("acquire first cache lock: %v", err)
	}

	secondFile, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		_ = first.Unlock()
		t.Fatalf("open second lock handle: %v", err)
	}
	if err := tryLockFile(secondFile); !isLockBusy(err) {
		_ = secondFile.Close()
		_ = first.Unlock()
		t.Fatalf("tryLockFile() error = %v, want a busy-lock error", err)
	}
	if err := secondFile.Close(); err != nil {
		_ = first.Unlock()
		t.Fatalf("close second lock handle: %v", err)
	}

	if err := first.Unlock(); err != nil {
		t.Fatalf("release first cache lock: %v", err)
	}
	second, err := acquireCacheLock(context.Background(), path)
	if err != nil {
		t.Fatalf("acquire released cache lock: %v", err)
	}
	if err := second.Unlock(); err != nil {
		t.Fatalf("release second cache lock: %v", err)
	}
	if err := second.Unlock(); !errors.Is(err, errCacheLockReleased) {
		t.Errorf("second unlock error = %v, want already-released error", err)
	}
}

func TestCacheLockHonorsCancellationWhileContended(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache", "init.lock")
	first, err := acquireCacheLock(context.Background(), path)
	if err != nil {
		t.Fatalf("acquire first cache lock: %v", err)
	}
	defer func() { _ = first.Unlock() }()

	ctx, cancel := context.WithCancel(context.Background())
	waiting := make(chan struct{})
	result := make(chan error, 1)
	var waitOnce sync.Once
	go func() {
		_, err := acquireCacheLockWithWaitHook(ctx, path, func() {
			waitOnce.Do(func() { close(waiting) })
		})
		result <- err
	}()

	<-waiting
	cancel()
	err = <-result
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("contended acquire error = %v, want context.Canceled", err)
	}
}

func TestInitializationLockRechecksCacheAfterAcquiring(t *testing.T) {
	path := filepath.Join(t.TempDir(), "init.lock")
	var checks atomic.Int32
	var builds atomic.Int32

	got, err := withInitializationLock(
		context.Background(),
		path,
		func() (string, bool) {
			if checks.Add(1) == 2 {
				return "cached", true
			}
			return "", false
		},
		func() (string, error) {
			builds.Add(1)
			return "built", nil
		},
	)
	if err != nil {
		t.Fatalf("withInitializationLock() error = %v", err)
	}
	if got != "cached" {
		t.Errorf("withInitializationLock() value = %q, want cached value", got)
	}
	if got := checks.Load(); got != 2 {
		t.Errorf("cache checks = %d, want initial and post-lock checks", got)
	}
	if got := builds.Load(); got != 0 {
		t.Errorf("builds = %d, want 0 after cache recheck", got)
	}
}

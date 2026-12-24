package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestBrowserManagerLockSerializesManagers(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "chrome-port")
	first := NewBrowserManager()
	second := NewBrowserManager()
	first.portFile = lockPath
	second.portFile = lockPath

	if err := first.lock(context.Background()); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		close(started)
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		err := second.lock(ctx)
		if err == nil {
			second.unlock()
		}
		result <- err
	}()
	<-started
	select {
	case err := <-result:
		first.unlock()
		t.Fatalf("second manager acquired the lock while first held it: %v", err)
	case <-time.After(120 * time.Millisecond):
	}

	first.unlock()
	if err := <-result; err != nil {
		t.Fatalf("second manager could not acquire the released lock: %v", err)
	}
}

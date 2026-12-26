package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestWaitForStartupBlocksUntilReady(t *testing.T) {
	app := NewApp()
	result := make(chan error, 1)
	go func() {
		result <- app.waitForStartup()
	}()

	select {
	case <-result:
		t.Fatal("waitForStartup returned before startup completed")
	case <-time.After(20 * time.Millisecond):
	}

	close(app.startupDone)
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("waitForStartup() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("waitForStartup did not return after startup completed")
	}
}

func TestWaitForStartupReturnsInitializationError(t *testing.T) {
	app := NewApp()
	want := errors.New("database unavailable")
	app.startupErr = want
	close(app.startupDone)

	if err := app.waitForStartup(); !errors.Is(err, want) {
		t.Fatalf("waitForStartup() error = %v, want wrapped %v", err, want)
	}
}

func TestServiceAutoStartQueueSpacing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		startedAt := time.Now()
		var ids []int64
		var delays []time.Duration
		runServiceAutoStartQueue(t.Context(), []int64{1, 2, 3}, func(id int64) {
			ids = append(ids, id)
			delays = append(delays, time.Since(startedAt))
		})
		if !slices.Equal(ids, []int64{1, 2, 3}) {
			t.Fatalf("started services = %v, want [1 2 3]", ids)
		}
		want := []time.Duration{10 * time.Second, 15 * time.Second, 20 * time.Second}
		if !slices.Equal(delays, want) {
			t.Fatalf("start times = %v, want %v", delays, want)
		}
	})
}

func TestServiceAutoStartQueueCancelsPendingServices(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var ids []int64
		runServiceAutoStartQueue(ctx, []int64{1, 2}, func(id int64) {
			ids = append(ids, id)
			cancel()
		})
		if !slices.Equal(ids, []int64{1}) {
			t.Fatalf("started services = %v, want [1]", ids)
		}
	})
}

func TestExistingDirectory(t *testing.T) {
	dir := t.TempDir()
	got, err := existingDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("existingDirectory() = %q, want %q", got, want)
	}
}

func TestExistingDirectoryRejectsInvalidPath(t *testing.T) {
	if _, err := existingDirectory(""); err == nil {
		t.Fatal("empty directory returned no error")
	}
	file := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(file, []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := existingDirectory(file); err == nil {
		t.Fatal("file path returned no error")
	}
}

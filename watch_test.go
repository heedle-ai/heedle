package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/heedle-ai/loom"
	"github.com/heedle-ai/warp"
)

// looked is what heedle up's watcher was when it was asked what to tell.
type looked struct {
	records       loom.Records
	prices, queue string
}

// watching runs heedle up's own watch, with check in place of asking
// Temporal, until the test ends. It returns what the watcher was at each
// look and what was shown.
func watching(t *testing.T, store, prices string, out io.Writer, check func(w *loom.Watcher) ([]loom.Notice, error)) (<-chan looked, <-chan string) {
	t.Helper()
	looks, shown := make(chan looked, 1000), make(chan string, 100)
	sys := system{notifyEvery: 5 * time.Millisecond,
		notify: func(_ context.Context, title, body string) error {
			shown <- title + " | " + body
			return nil
		},
		check: func(_ context.Context, w *loom.Watcher) ([]loom.Notice, error) {
			select {
			case looks <- looked{w.Records, w.PricesFile, w.Queue}:
			default:
			}
			return check(w)
		}}.withDefaults(io.Discard)
	c, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		watch(c, sys, "127.0.0.1:1", "q", "http://127.0.0.1:8080", store, prices, out)
	}()
	t.Cleanup(func() { cancel(); <-done })
	return looks, shown
}

// within waits for what ch gives next.
func within[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(10 * time.Second):
		t.Fatalf("waited 10 s for %s", what)
		panic("unreachable")
	}
}

// TestInv_UpsWatchGivesItsWatcherTheStore: the watcher that heedle up's
// own watch asks, at every look, is on the UI's queue with the prices
// file the UI reads, and has the home's store once the UI has made it and
// not before (looking makes nothing); a notice the watcher then gives,
// that a schedule is heading over its budget, is shown with the address
// of the Schedules page. This runs watch itself: with the store or the
// prices no longer handed to its watcher, it fails. (The review of
// roadmap 12, B1: TestInv_UpsWatcherReadsTheStore only calls watch's
// helpers.)
func TestInv_UpsWatchGivesItsWatcherTheStore(t *testing.T) {
	home := t.TempDir()
	store, prices := filepath.Join(home, "store.git"), filepath.Join(home, "prices.json")
	told := false
	looks, shown := watching(t, store, prices, io.Discard, func(w *loom.Watcher) ([]loom.Notice, error) {
		if w.Records == nil || told {
			return nil, nil
		}
		told = true // only watch's goroutine reads or writes it
		return []loom.Notice{{Key: "forecast:news/2026-12/0.50", Schedule: "news", Title: "heedle: news is heading over its budget", Body: "It pauses when it gets there."}}, nil
	})
	first := within(t, looks, "the watcher's first look")
	if first.records != nil || first.prices != prices || first.queue != "q" {
		t.Fatalf("before the UI made the store: %+v", first)
	}
	if _, err := os.Stat(store); !os.IsNotExist(err) {
		t.Fatalf("looking for the store made it: %v", err)
	}
	s, err := warp.Init(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	id, err := s.PutBlob(ctx, []byte("a record"))
	if err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(10 * time.Second); ; {
		l := within(t, looks, "a look with the store")
		if time.Now().After(deadline) {
			t.Fatal("for 10 s after the UI made the store, the watcher was never given it")
		}
		if l.prices != prices || l.queue != "q" {
			t.Fatalf("a later look: %+v", l)
		}
		if l.records == nil {
			continue
		}
		if b, err := l.records.Blob(ctx, id); err != nil || string(b) != "a record" {
			t.Fatalf("the watcher reads another store: %q %v", b, err)
		}
		break
	}
	if got, want := within(t, shown, "the notice"), "heedle: news is heading over its budget | It pauses when it gets there. http://127.0.0.1:8080/#/schedules"; got != want {
		t.Errorf("shown %q, want %q", got, want)
	}
	if refs, err := s.Refs(ctx, "refs/"); err != nil || len(refs) != 0 {
		t.Errorf("watching moved a ref: %v %v", refs, err)
	}
}

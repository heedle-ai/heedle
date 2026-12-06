package main

import (
	"context"
	"errors"
	"fmt"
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
	records             loom.Records
	prices, queue, told string
}

// watching runs heedle up's own watch, with check in place of asking
// Temporal, until the test ends. It returns what the watcher was at each
// look and what was shown.
func watching(t *testing.T, store, prices, told string, out io.Writer, check func(w *loom.Watcher) ([]loom.Notice, error)) (<-chan looked, <-chan string) {
	t.Helper()
	looks, shown := make(chan looked, 1000), make(chan string, 100)
	sys := system{notifyEvery: 5 * time.Millisecond,
		notify: func(_ context.Context, title, body string) error {
			shown <- title + " | " + body
			return nil
		},
		check: func(_ context.Context, w *loom.Watcher) ([]loom.Notice, error) {
			select {
			case looks <- looked{w.Records, w.PricesFile, w.Queue, w.ToldFile}:
			default:
			}
			return check(w)
		}}.withDefaults(io.Discard)
	c, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		watch(c, sys, "127.0.0.1:1", "q", "http://127.0.0.1:8080", store, prices, told, out)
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
	looks, shown := watching(t, store, prices, filepath.Join(home, "told.json"), io.Discard, func(w *loom.Watcher) ([]loom.Notice, error) {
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

// TestInv_UpKeepsWhatItToldInItsHome: heedle up gives its watcher
// told.json in its home to keep the budgets it told of in (loom's
// Watcher.ToldFile), beside the home's store and prices, so the notice
// that a schedule is heading over its budget is told once for a schedule,
// a month and a budget however often heedle up is started (loom's
// TestInv_HeadingOverBudgetIsToldOnceAcrossWatchers starts watcher after
// watcher on one file). This runs up itself, with a machine that starts
// nothing. (The review of roadmap 12, B2.)
func TestInv_UpKeepsWhatItToldInItsHome(t *testing.T) {
	home := t.TempDir()
	if _, err := warp.Init(ctx, filepath.Join(home, "store.git")); err != nil {
		t.Fatal(err)
	}
	m := &machine{goos: "linux", has: map[string]bool{"git": true, "podman": true, "temporal": true}}
	sys := m.system()
	c, cancel := context.WithCancel(ctx)
	defer cancel()
	sys.serve = func(ctx context.Context, _ []string, _ io.Writer) error { // the UI, until heedle up is stopped
		<-ctx.Done()
		return nil
	}
	looks := make(chan looked, 1)
	sys.notifyEvery = 5 * time.Millisecond
	sys.check = func(_ context.Context, w *loom.Watcher) ([]loom.Notice, error) {
		if w.Records != nil {
			select {
			case looks <- looked{w.Records, w.PricesFile, w.Queue, w.ToldFile}:
			default:
			}
		}
		return nil, nil
	}
	done := make(chan error, 1)
	go func() {
		done <- up(c, []string{"-home", home, "-temporal-port", fmt.Sprint(freePort(t)), "-temporal-ui-port", fmt.Sprint(freePort(t))}, io.Discard, sys)
	}()
	var l looked
	select {
	case l = <-looks:
	case err := <-done:
		t.Fatalf("heedle up stopped: %v", err)
	case <-time.After(20 * time.Second):
		t.Fatal("heedle up's watcher never looked with the home's store")
	}
	if l.told != filepath.Join(home, "told.json") || l.prices != filepath.Join(home, "prices.json") {
		t.Errorf("the watcher keeps what it told in %q and reads prices from %q; want told.json and prices.json in %s", l.told, l.prices, home)
	}
	cancel()
	if err := <-done; err != nil {
		t.Errorf("heedle up: %v", err)
	}
	// heedle only names the file: asking nothing of loom's watcher wrote none.
	if _, err := os.Stat(filepath.Join(home, "told.json")); !os.IsNotExist(err) {
		t.Errorf("heedle wrote told.json itself: %v", err)
	}
}

// TestInv_WatchSaysWhatCantBeAsked: when the watcher can't work out where
// budgets are heading though Temporal answered (the store can't be read,
// told.json can't be written: loom's ErrForecast), heedle up says that,
// each problem once, and never that Temporal can't be asked or answers
// again. When Temporal can't be asked it says so once, and once that it
// answers again; an answer with only a budgets problem is an answer.
// Notices that come with a problem are still shown. (The review of
// roadmap 12, B2: a store error was printed as "can't ask Temporal".)
func TestInv_WatchSaysWhatCantBeAsked(t *testing.T) {
	home := t.TempDir()
	disk := fmt.Errorf("%w: %w", loom.ErrForecast, errors.New("the store's disk is gone"))
	file := fmt.Errorf("%w: %w", loom.ErrForecast, errors.New("what was told can't be kept"))
	refused := errors.New("connection refused")
	type answer struct {
		notices []loom.Notice
		err     error
	}
	answers := []answer{
		{nil, disk}, {nil, disk}, {nil, nil}, {nil, disk}, // one problem: said once
		{[]loom.Notice{{Key: "k", Title: "heedle: news is heading over its budget", Body: "Told.", Schedule: "news"}}, file}, // another, with a notice
		{nil, refused}, {nil, refused}, // Temporal down: said once
		{nil, disk}, // Temporal answered, the store still can't be read
		{nil, refused}, {nil, nil},
	}
	var out syncBuffer
	looked := make(chan int, len(answers)+1)
	i := 0
	_, shown := watching(t, filepath.Join(home, "store.git"), filepath.Join(home, "prices.json"), filepath.Join(home, "told.json"), &out, func(*loom.Watcher) ([]loom.Notice, error) {
		if i >= len(answers) {
			if i == len(answers) {
				looked <- i // every answer has been given, and what it said printed
			}
			i++
			return nil, nil
		}
		a := answers[i]
		i++
		return a.notices, a.err
	})
	within(t, looked, "every answer to be given")
	if got := within(t, shown, "the notice that came with a problem"); got != "heedle: news is heading over its budget | Told. http://127.0.0.1:8080/#/schedules" {
		t.Errorf("shown %q", got)
	}
	want := "notifications: can't tell where budgets are heading: the store's disk is gone\n" +
		"notifications: can't tell where budgets are heading: what was told can't be kept\n" +
		"notifications: can't ask Temporal: connection refused\n" +
		"notifications: Temporal answers again\n" +
		"notifications: can't tell where budgets are heading: the store's disk is gone\n" +
		"notifications: can't ask Temporal: connection refused\n" +
		"notifications: Temporal answers again\n"
	if got := out.String(); got != want {
		t.Errorf("heedle up said:\n%s\nwant:\n%s", got, want)
	}
}

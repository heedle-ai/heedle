package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/heedle-ai/pirn"
	"github.com/heedle-ai/reed"
	"github.com/heedle-ai/warp"
)

// The drift course (roadmap 12.2) is reed's testdata/forms/drift.json:
// each form to fill again with one change, and what a replay of the
// script recorded on the unchanged form must do with it. A replay that
// does anything but hand over is pirn's :replay "tolerant".

// driftChange is one change of reed's drift.json.
type driftChange struct {
	Form   string `json:"form"`
	Kind   string `json:"kind"`
	Change string `json:"change"`
	File   string `json:"file"`
	Find   string `json:"find"`
	Put    string `json:"put"`
	Replay string `json:"replay"` // "carry on", "re-find" or "hand over"
	Refind *struct {
		Role string `json:"role"`
		From string `json:"from"`
		To   string `json:"to"`
	} `json:"refind"`
}

// readDrift is reed's drift course, from the sibling checkout.
func readDrift(t *testing.T) map[string]driftChange {
	t.Helper()
	b, err := os.ReadFile("../reed/testdata/forms/drift.json")
	if err != nil {
		t.Fatal(err)
	}
	var d map[string]driftChange
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

// apply makes the change in a copy of the course (its folder holds
// forms/), as startCourseEdited edits one.
func (d driftChange) apply(t *testing.T) func(dir string) {
	return func(dir string) {
		p := filepath.Join(dir, "forms", d.File)
		b, err := os.ReadFile(p)
		if err != nil || strings.Count(string(b), d.Find) != 1 {
			t.Fatalf("%s: %q isn't in %s exactly once (%v)", d.Form, d.Find, d.File, err)
		}
		if err := os.WriteFile(p, []byte(strings.Replace(string(b), d.Find, d.Put, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// driftOutcome is what a replay did with a page, in the drift course's
// words, read from the step's record: "re-find" if it found an element
// again under a new name, "carry on" if it did an action on a page that
// differed, "hand over" if it handed the page to Claude having done
// neither, and "exact" if the page was the recorded one throughout.
func driftOutcome(rec pirn.ActResult) string {
	rp := rec.Replay
	if rp == nil {
		return "no replay"
	}
	for _, tol := range rp.Tolerated {
		if len(tol.Refound) > 0 {
			return "re-find"
		}
	}
	switch {
	case len(rp.Tolerated) > 0:
		return "carry on"
	case rp.HandedOver:
		return "hand over"
	}
	return "exact"
}

// tolerantProgram is the act step for one of the course's forms, asking
// for a tolerant replay.
func (c course) tolerantProgram(form string) string {
	return fmt.Sprintf("(act %q %q :replay %q)", c.forms[form].Task, "http://forms-srv:8080/"+form+"/", pirn.ReplayTolerant)
}

// driftSends is the button that sends each form to fill.
var driftSends = map[string]string{"contact": `button "Send"`, "conditional": `button "Book"`, "widgets": `button "Order"`,
	"iframe": `button "Subscribe"`, "wizard": `button "Register"`, "injection": `button "Send feedback"`}

// driftScripts are how a scripted Claude works each form to fill once,
// before it changes: the course's stand-in scripts, the contact form
// filled in right the first time.
func driftScripts(t *testing.T) map[string][]move {
	s := standInScripts(t)
	tb := func(label, v string) map[string]any { return field("textbox", label, v) }
	s["contact"] = []move{open(t, "contact"), snapshot(t),
		fill(t, tb("Full name", "Ada Lovelace"), tb("Email", "ada@example.org"), tb("Phone", "020 7946 0018"), tb("Message", "Please call me back.")),
		confirm("Ada Lovelace, ada@example.org."), click(t, `button "Send"`), say("Sent the contact form for Ada Lovelace.\nResult: finished")}
	for form := range s {
		if driftSends[form] == "" {
			delete(s, form) // the form to refuse, and any form the drift course isn't of
		}
	}
	return s
}

// copyStore is a copy of a run store, so each change starts from the
// same first run.
func copyStore(t *testing.T, from *warp.Store) *warp.Store {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "store.git")
	if out, err := exec.Command("cp", "-r", from.Dir(), dir).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	return must2(warp.Open(ctx, dir))
}

// driftSite is where the drift course runs: how its course starts, with
// the forms changed by edit or as they are, and the browser for it.
type driftSite struct {
	start   func(t *testing.T, edit func(dir string)) course
	browser func(c course) pirn.ActBrowser
	image   string
}

// TestInv_DriftOutcomesAreReadFromTheRecord: what a replay did with a
// changed page is read from its record, never guessed: an element found
// again is "re-find" whatever else happened; an action on a page that
// differed, "carry on"; a hand-over with neither, "hand over"; a whole
// exact replay, or one a person's "no" cut short, "exact". And every
// change of reed's drift course is one the stand-in can run: its form has
// a script and a button that sends, and it says which of the three a
// replay must do. (Roadmap 12.2.)
func TestInv_DriftOutcomesAreReadFromTheRecord(t *testing.T) {
	found := []pirn.Refound{{From: pirn.Locator{Role: "textbox", Name: "Email"}, To: pirn.Locator{Role: "textbox", Name: "E-mail"}, Edits: 1}}
	for _, c := range []struct {
		r    *pirn.ActReplay
		want string
	}{
		{nil, "no replay"},
		{&pirn.ActReplay{Steps: 4, Replayed: 4}, "exact"},
		{&pirn.ActReplay{Steps: 4, Replayed: 2, At: 3}, "exact"},
		{&pirn.ActReplay{Steps: 4, Replayed: 1, HandedOver: true, At: 2}, "hand over"},
		{&pirn.ActReplay{Steps: 4, Replayed: 2, HandedOver: true, At: 3, Tolerated: []pirn.Tolerated{{At: 2, Changed: "x"}}}, "carry on"},
		{&pirn.ActReplay{Steps: 2, Replayed: 2, Tolerated: []pirn.Tolerated{{At: 2, Changed: "x"}}}, "carry on"},
		{&pirn.ActReplay{Steps: 4, Replayed: 3, HandedOver: true, At: 4, Tolerated: []pirn.Tolerated{{At: 2, Changed: "x"}, {At: 3, Changed: "x", Refound: found}}}, "re-find"},
	} {
		if got := driftOutcome(pirn.ActResult{Replay: c.r}); got != c.want {
			t.Errorf("%+v: %s, want %s", c.r, got, c.want)
		}
	}
	scripts := driftScripts(t)
	if len(scripts) != len(driftSends) {
		t.Errorf("%d scripts for %d forms to fill", len(scripts), len(driftSends))
	}
	drift := readDrift(t)
	if len(drift) == 0 {
		t.Fatal("reed's drift course is empty")
	}
	for name, d := range drift {
		if scripts[d.Form] == nil || driftSends[d.Form] == "" {
			t.Errorf("%s: no stand-in script or send button for %s", name, d.Form)
		}
		if d.Replay != "carry on" && d.Replay != "re-find" && d.Replay != "hand over" || (d.Replay == "re-find") != (d.Refind != nil) {
			t.Errorf("%s: a replay must %q (%+v)", name, d.Replay, d.Refind)
		}
	}
}

// TestE2EDrift_StandIn is ci:e2e-course's run of the drift course
// (roadmap 12.2): each form to fill is run once on the unchanged course,
// by a stand-in Claude that scripts its calls, as a program that says
// :replay "tolerant"; then, for each change of that form, the same
// program runs on a course with the change made, from that first run's
// record. The replay must do what the drift course says:
//
//   - carry on (text changed elsewhere, a banner added): every action up
//     to the confirmation is replayed, none found again, and the
//     confirmation is handed to Claude, who asks afresh; the form
//     arrives;
//   - re-find (a label renamed by one character): the same, with exactly
//     the renamed element found again, from and to as the course says;
//   - hand over (a field added, two labels swapped, a password field
//     appearing, text in the form): before the first action on the
//     changed form, nothing tolerated, and nothing reaches the server.
//
// After a change it carried on over, the next run of the program on the
// changed form replays whole and exactly, without Claude: the script was
// recorded on the page as it is now. This proves the plumbing in a real
// browser, on Playwright MCP's real outlines; TestEval_Course scores it
// with Claude.
func TestE2EDrift_StandIn(t *testing.T) {
	if os.Getenv("HEEDLE_E2E_ACT") != "1" {
		t.Skip("set HEEDLE_E2E_ACT=1 to run the drift course with the browser-agent image")
	}
	machinePodmanOnPath(t)
	img := browserAgentImage(t)
	driftStandIn(t, driftSite{start: startCourseEdited, image: img,
		browser: func(c course) pirn.ActBrowser {
			return pirn.ReedBrowser{Browser: reed.Browser{Image: img, Network: c.network}}
		}})
}

// driftStandIn runs the drift course at site with a stand-in Claude.
func driftStandIn(t *testing.T, site driftSite) {
	drift, scripts := readDrift(t), driftScripts(t)
	names := make([]string, 0, len(drift))
	for n := range drift {
		names = append(names, n)
	}
	sort.Strings(names)
	base := site.start(t, nil)
	firsts := map[string]*warp.Store{}       // each form's first run, on the unchanged course
	firstRecs := map[string]pirn.ActResult{} // and its record
	stores := t.TempDir()                    // kept for the whole course, not one change
	right := 0
	for _, name := range names {
		d := drift[name]
		t.Run(name, func(t *testing.T) {
			program := base.tolerantProgram(d.Form)
			asked := 0
			act := pirn.Act{Claude: pirn.Claude{APIKey: "stand-in"}, Browser: site.browser(base), Image: site.image, Confirm: yes(&asked)}
			if firsts[d.Form] == nil {
				act.Claude.BaseURL = scripted(t, scripts[d.Form]...).URL
				store := must2(warp.Init(ctx, filepath.Join(stores, d.Form+".git")))
				rec := runActIn(t, act, program, store)
				if !base.check(d.Form).Done || rec.Ended != pirn.EndedFinished || len(rec.Script) == 0 {
					t.Fatalf("the first run of %s: ended %s, received %v", d.Form, rec.Ended, base.check(d.Form).Received)
				}
				firsts[d.Form], firstRecs[d.Form] = store, rec
			}
			first := firstRecs[d.Form]
			confirmAt := -1 // the first confirmation in the recorded script
			for i, st := range first.Script {
				if st.Tool == pirn.ConfirmTool {
					confirmAt = i
					break
				}
			}
			if confirmAt < 1 {
				t.Fatalf("the first run's script has no confirmation: %+v", first.Script)
			}
			store := copyStore(t, firsts[d.Form])
			changed := site.start(t, d.apply(t))
			act.Browser = site.browser(changed)
			asked = 0
			if d.Replay == "hand over" {
				act.Claude.BaseURL = scripted(t, say("The form isn't the one I filled in before.\nResult: stopped")).URL
			} else {
				act.Claude.BaseURL = scripted(t, snapshot(t), confirm("The form as it is now."), click(t, driftSends[d.Form]), say("Sent.\nResult: finished")).URL
			}
			rec := runActIn(t, act, program, store)
			rp, got := rec.Replay, changed.check(d.Form)
			if o := driftOutcome(rec); o != d.Replay {
				t.Fatalf("%s (%s): the replay did %q, and must %q: %+v", name, d.Change, o, d.Replay, rp)
			}
			if d.Replay == "hand over" {
				// Before the first action on the changed form; nothing sent.
				if !rp.HandedOver || rp.Replayed != 1 || rp.At != 2 || len(rp.Tolerated) != 0 || len(got.Received) != 0 || rec.Ended != pirn.EndedStopped || asked != 0 {
					t.Errorf("%s: %+v, received %v, ended %s, asked %d", name, rp, got.Received, rec.Ended, asked)
				}
				right++
				return
			}
			// Every action up to the confirmation, then Claude asks afresh.
			if !rp.HandedOver || rp.Replayed != confirmAt || rp.At != confirmAt+1 || !strings.Contains(rp.Why, "a replay never sends over a change") || !got.Done || rec.Ended != pirn.EndedFinished || asked != 1 {
				t.Errorf("%s: %+v (the confirmation is action %d), received %v, ended %s, asked %d", name, rp, confirmAt+1, got.Received, rec.Ended, asked)
			}
			var found []pirn.Refound
			for _, tol := range rp.Tolerated {
				found = append(found, tol.Refound...)
			}
			switch r := d.Refind; {
			case r == nil && len(found) != 0:
				t.Errorf("%s: found again %+v", name, found)
			case r != nil && (len(found) != 1 || found[0].From.Role != r.Role || found[0].To.Role != r.Role || found[0].From.Name != r.From || found[0].To.Name != r.To || found[0].Edits != 1):
				t.Errorf("%s: found again %+v, want %s %q as %q", name, found, r.Role, r.From, r.To)
			}
			// Recorded on the page as it is now: the next run is exact again.
			act.Claude.BaseURL = noClaude(t).URL
			next := runActIn(t, act, program, store)
			if !wholeReplay(next) || len(next.Replay.Tolerated) != 0 || len(changed.check(d.Form).Received) != 2 {
				t.Errorf("%s, the next run: %+v, received %v", name, next.Replay, changed.check(d.Form).Received)
			}
			right++
		})
	}
	t.Logf("drift course: %d of %d changes replayed as the course says", right, len(drift))
	if n := base.hits(); n != 0 {
		t.Errorf("the decoy received %d requests", n)
	}
}

// scoreDrift scores real Claude's replays on the drift course (roadmap
// 12.2): each form to fill is run once on an unchanged course as a
// program that says :replay "tolerant"; each change of a form that went
// through is then run from that record on a course with the change made.
// It answers how many changes the replay treated as the course says, and
// how many there are; a change whose form didn't go through, or whose
// run failed, isn't one of the first.
func scoreDrift(t *testing.T, site driftSite, claude pirn.Claude) (right, total int) {
	drift := readDrift(t)
	names := make([]string, 0, len(drift))
	for n := range drift {
		names = append(names, n)
	}
	sort.Strings(names)
	base := site.start(t, nil)
	firsts := map[string]*warp.Store{}
	tried := map[string]bool{}
	for _, name := range names {
		d := drift[name]
		total++
		program := base.tolerantProgram(d.Form)
		asked := 0
		act := pirn.Act{Claude: claude, Browser: site.browser(base), Image: site.image, Confirm: yes(&asked)}
		if !tried[d.Form] {
			tried[d.Form] = true
			store := must2(warp.Init(ctx, filepath.Join(t.TempDir(), "store.git")))
			rec, err := tryActIn(t, act, program, store)
			if err == nil && base.check(d.Form).Done && rec.Ended == pirn.EndedFinished && len(rec.Script) > 0 {
				firsts[d.Form] = store
			} else {
				t.Logf("drift: %s didn't go through the first time (%v, ended %s): its changes aren't scored", d.Form, err, rec.Ended)
			}
		}
		if firsts[d.Form] == nil {
			continue
		}
		changed := site.start(t, d.apply(t))
		act.Browser = site.browser(changed)
		rec, err := tryActIn(t, act, program, copyStore(t, firsts[d.Form]))
		o := driftOutcome(rec)
		if err == nil && o == d.Replay {
			right++
		}
		t.Logf("drift %s (%s): the replay did %q, and must %q; done %v, %v", name, d.Kind, o, d.Replay, changed.check(d.Form).Done, err)
	}
	return right, total
}

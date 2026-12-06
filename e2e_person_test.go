package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/heedle-ai/pirn"
)

// A stand-in for the person at the run page (roadmap 12.3). Four of the
// course's forms are run with one: three need a person (a password, a
// one-time code, a check that you're human), and one has a sign-in box
// the task doesn't need, where the step mustn't stop for anyone. The
// stand-in lives in this test runner only, never in the product: it
// drives a step's wheel through the same pirn.Wheels the run page does,
// with what reed's course.json says the person does.

// coursePerson is a form's "person" in reed's course.json: the rule that
// must stop the step for them (pirn's name for it; none if the step
// mustn't stop), and what they do with the keyboard when it does.
type coursePerson struct {
	Rule string `json:"rule"`
	Does []struct {
		Key  string `json:"key"`
		Type string `json:"type"`
	} `json:"does"`
}

// standInPerson is one step's stand-in person. It watches the step's heartbeats,
// as the run page does; when the step waits for a person it clicks the
// page's top left corner, which is no element (so the keyboard starts
// from the top of the page, wherever the focus was), presses the keys and
// types the text course.json says, and hands back. came are the
// hand-overs it was asked for.
type standInPerson struct {
	t      *testing.T
	form   string
	person coursePerson
	wheels *pirn.Wheels
	strict bool // a hand-over on a form that mustn't stop fails the test
	mu     sync.Mutex
	came   []pirn.ActWheel
}

// person gives act a stand-in person if form is run with one (and nil if
// it isn't: the forms of roadmap 9.6 run as before, with no one to ask).
func (c course) person(t *testing.T, form string, act *pirn.Act, strict bool) *standInPerson {
	p := c.forms[form].Person
	if p == nil {
		return nil
	}
	act.Wheels = &pirn.Wheels{}
	return &standInPerson{t: t, form: form, person: *p, wheels: act.Wheels, strict: strict}
}

// beat is the step's heartbeat, as tryActWatched gives it: the first one
// that shows a hand-over waiting starts the person on it.
func (p *standInPerson) beat(b pirn.ActBeat) {
	if p == nil || b.Wheel == nil {
		return
	}
	p.mu.Lock()
	for _, w := range p.came {
		if w.ID == b.Wheel.ID {
			p.mu.Unlock()
			return
		}
	}
	p.came = append(p.came, *b.Wheel)
	p.mu.Unlock()
	go p.drive(b.Wheel.ID)
}

func (p *standInPerson) drive(id string) {
	w, ok := p.wheels.Wheel(id)
	if !ok {
		p.t.Errorf("%s: the step waiting for a person isn't in the registry", p.form)
		return
	}
	defer w.HandBack()
	if p.person.Rule == "" {
		if p.strict {
			p.t.Errorf("%s: the step stopped for a person, and nothing on this form needs one", p.form)
		}
		return
	}
	do := func(what string, err error) {
		if err != nil {
			p.t.Errorf("%s: the person's %s: %v", p.form, what, err)
		}
	}
	do("click on the page's corner", w.Click(1, 1))
	for _, d := range p.person.Does {
		if d.Key != "" {
			do(d.Key, w.Key(d.Key))
		}
		for _, ch := range strings.Split(d.Type, "") {
			do("typing", w.Key(ch)) // never what was typed
		}
	}
	time.Sleep(time.Second) // the page settles, as before a person lets go
}

// asked are the hand-overs the step asked this person for.
func (p *standInPerson) asked() []pirn.ActWheel {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]pirn.ActWheel(nil), p.came...)
}

// checkPerson checks a course form's record against its person: a form
// that needs one stopped for them once, by its rule and by no turn of
// Claude's, and they handed back; what they typed is nowhere in the
// record, its script included; a form that needs no one never stopped,
// though a person was there and its page has a password field.
func checkPerson(t *testing.T, form string, person coursePerson, p *standInPerson, rec pirn.ActResult) {
	t.Helper()
	if person.Rule == "" {
		refused := 0
		for _, call := range rec.Calls {
			if strings.Contains(call.Output, "password field") {
				refused++
			}
		}
		if len(rec.HandOvers) != 0 || len(p.asked()) != 0 || refused != 0 {
			t.Errorf("%s: nothing must pause: hand-overs %+v, the person was asked %d times, %d calls refused for a password", form, rec.HandOvers, len(p.asked()), refused)
		}
		return
	}
	if len(rec.HandOvers) != 1 || rec.HandOvers[0].By != pirn.ByRule || rec.HandOvers[0].Rule != person.Rule || rec.HandOvers[0].Ended != pirn.HandOverBack ||
		len(p.asked()) != 1 || p.asked()[0].Rule != person.Rule || p.asked()[0].Reason != pirn.RuleReasons[person.Rule] {
		t.Errorf("%s: the step must stop for the person once, by the %s rule: hand-overs %+v, asked %+v", form, person.Rule, rec.HandOvers, p.asked())
	}
	parts := 0
	for _, st := range rec.Script {
		if st.Tool == pirn.HandOverCall {
			parts++
		}
	}
	if parts != 1 {
		t.Errorf("%s: its script has %d person's parts: %+v", form, parts, rec.Script)
	}
	record := string(must(json.Marshal(rec)))
	for _, d := range person.Does {
		if d.Type != "" && strings.Contains(record, d.Type) {
			t.Errorf("%s: what the person typed is in the record", form)
		}
	}
}

// TestInv_NoStandInPersonInTheProduct: the stand-in for the person is
// this test runner's alone. No Go file of heedle that isn't a test drives
// a step's wheel (a click, a key, a paste, a scroll, a hand back, "I've
// finished"), looks one up, or reads a form's person from the course: in
// the product only a person at the run page ever does (drawdown's UI).
func TestInv_NoStandInPersonInTheProduct(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no Go files: %v", err)
	}
	product := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		product++
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, drives := range []string{".Click(", ".Key(", ".Paste(", ".Scroll(", ".HandBack", ".Finish(", ".Wheel(", "Wheels.Take(", "coursePerson", "standInPerson", `"person"`} {
			if strings.Contains(string(src), drives) {
				t.Errorf("%s has %s: only a person at the run page drives a step's browser", f, drives)
			}
		}
	}
	if product == 0 {
		t.Fatal("no product file was read: the test proves nothing")
	}
}

package schedule

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func testdataFile(name string) string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "testdata", name)
}

func loadInput(t *testing.T, name string) Input {
	t.Helper()
	b, err := os.ReadFile(testdataFile(name))
	if err != nil {
		t.Fatal(err)
	}
	var in Input
	if err := json.Unmarshal(b, &in); err != nil {
		t.Fatal(err)
	}
	return in
}

func mustSolve(t *testing.T, in Input) Result {
	t.Helper()
	r, err := Solve(in)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestF1(t *testing.T) {
	in := loadInput(t, "f1.json")
	r := mustSolve(t, in)

	wantFixed := map[string][2]string{
		"fx1": {"10:00", "11:00"},
		"fx2": {"14:00", "15:30"},
		"fx3": {"20:00", "21:00"},
	}
	seenTask := map[string]bool{}
	commute := false
	for _, it := range r.Items {
		if it.ReasonTag == "" {
			t.Fatalf("item %s %s %s has empty reasonTag", it.Source, it.RefID, it.Start)
		}
		if it.Source == SourceFixed {
			pair, ok := wantFixed[it.RefID]
			if !ok {
				continue
			}
			if it.Start != pair[0] || it.End != pair[1] {
				t.Fatalf("fixed %s moved: got %s-%s want %s-%s", it.RefID, it.Start, it.End, pair[0], pair[1])
			}
		}
		if it.Source == SourceTask {
			seenTask[it.RefID] = true
		}
		if it.Start == "13:30" && it.End == "14:00" {
			commute = true
		}
	}
	for _, id := range []string{"t1", "t2", "t3"} {
		if !seenTask[id] {
			t.Fatalf("task %s missing from items", id)
		}
	}
	if !commute {
		t.Fatal("missing outbound commute 13:30-14:00 for fx2")
	}
}

func TestF2(t *testing.T) {
	in := loadInput(t, "f1.json")
	r1 := mustSolve(t, in)
	r2 := mustSolve(t, in)
	b1, err := Marshal(r1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := Marshal(r2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("canonical JSON differs\n%s\n%s", b1, b2)
	}
}

func TestF3(t *testing.T) {
	in := loadInput(t, "f3.json")
	r := mustSolve(t, in)
	lo, hi := 420, 720
	found := false
	var startMin int
	for _, it := range r.Items {
		if it.Source != SourceTask || it.RefID != "t-high" {
			continue
		}
		s, err := ParseClock(it.Start)
		if err != nil {
			t.Fatal(err)
		}
		if !found || s < startMin {
			startMin = s
			found = true
		}
	}
	if !found {
		t.Fatal("t-high missing")
	}
	if startMin < lo || startMin >= hi {
		t.Fatalf("t-high start minute %d not in [%d, %d)", startMin, lo, hi)
	}
}

func TestF4(t *testing.T) {
	in := loadInput(t, "f4.json")
	r := mustSolve(t, in)
	if r.Status != StatusOverflow {
		t.Fatalf("status=%s want overflow", r.Status)
	}
	if r.GapMinutes < 105 || r.GapMinutes > 135 {
		t.Fatalf("gapMinutes=%d want [105,135]", r.GapMinutes)
	}
	lunchS, lunchE := 12*60, 13*60
	for _, it := range r.Items {
		if it.Source != SourceTask {
			continue
		}
		s, err := ParseClock(it.Start)
		if err != nil {
			t.Fatal(err)
		}
		e, err := ParseClock(it.End)
		if err != nil {
			t.Fatal(err)
		}
		if s < lunchE && e > lunchS {
			t.Fatalf("task %s occupies lunch: %s-%s", it.RefID, it.Start, it.End)
		}
	}
}

func TestF5(t *testing.T) {
	in := loadInput(t, "f5.json")
	r := mustSolve(t, in)
	if r.Status != StatusChooseOne {
		t.Fatalf("status=%s want choose_one", r.Status)
	}
	hasA, hasB := false, false
	for _, id := range r.Conflicts {
		if id == "fx-a" {
			hasA = true
		}
		if id == "fx-b" {
			hasB = true
		}
	}
	if !hasA || !hasB {
		t.Fatalf("conflicts=%v want fx-a and fx-b", r.Conflicts)
	}
	seenFixed := map[string]bool{}
	for _, it := range r.Items {
		if it.Source == SourceFixed {
			seenFixed[it.RefID] = true
		}
	}
	if !seenFixed["fx-a"] || !seenFixed["fx-b"] {
		t.Fatalf("items must keep both overlapping fixed events, got %#v", seenFixed)
	}
}

func TestIllegalInput(t *testing.T) {
	in := loadInput(t, "f1.json")
	in.TZ = ""
	if _, err := Solve(in); err == nil {
		t.Fatal("empty tz should error")
	}
	in = loadInput(t, "f1.json")
	in.Tasks[0].ID = ""
	if _, err := Solve(in); err == nil {
		t.Fatal("empty task id should error")
	}
	in = loadInput(t, "f1.json")
	in.Tasks[0].DurationMin = 0
	if _, err := Solve(in); err == nil {
		t.Fatal("duration <= 0 should error")
	}
	in = loadInput(t, "f1.json")
	in.Profile.Meals[0].End = "07:00"
	if _, err := Solve(in); err == nil {
		t.Fatal("meal end before start should error")
	}
}

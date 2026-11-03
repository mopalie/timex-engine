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
	// PreferWhole 改变可排量，gap 会比纯 leftmost 略大；仍应明显溢出且不占午饭。
	if r.GapMinutes < 105 || r.GapMinutes > 180 {
		t.Fatalf("gapMinutes=%d want [105,180]", r.GapMinutes)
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

func TestPreferWholeSkipsTinyHole(t *testing.T) {
	in := loadInput(t, "f6_prefer_whole.json")
	r := mustSolve(t, in)
	if r.Status != StatusOK {
		t.Fatalf("status=%s want ok", r.Status)
	}
	var blocks []Item
	for _, it := range r.Items {
		if it.Source == SourceTask && it.RefID == "t-whole" {
			blocks = append(blocks, it)
		}
	}
	if len(blocks) != 1 {
		t.Fatalf("want 1 contiguous block after breakfast, got %d: %+v", len(blocks), blocks)
	}
	if blocks[0].Start != "07:45" || blocks[0].End != "08:45" {
		t.Fatalf("want 07:45-08:45 after breakfast, got %s-%s", blocks[0].Start, blocks[0].End)
	}
	if blocks[0].BlockCount != 1 {
		t.Fatalf("blockCount=%d want 1", blocks[0].BlockCount)
	}
}

func TestPreferWindowUsesDaytimeFirst(t *testing.T) {
	// 08:00–09:00 在窗外且空着，09:00–12:00 窗内有洞，晚上也空；任务必须落在窗内。
	in := Input{
		Date:   "2026-09-21",
		Now:    "08:00",
		TZ:     "Asia/Shanghai",
		Params: Params{MaxBlockMinutes: 120, MinHoleMinutes: 20, BreakMinutes: 15},
		Profile: Profile{
			Wake: "08:00", Sleep: "23:00",
			Meals: []Meal{
				{ID: "lunch", Start: "12:00", End: "13:00"},
				{ID: "dinner", Start: "18:30", End: "19:30"},
			},
			MinFreeMinutes: 0,
		},
		Fixed: []FixedEvent{
			{ID: "busy-pm", Name: "busy", Start: "13:00", DurationMin: 330}, // 13:00–18:30
		},
		Tasks: []Task{
			{ID: "coffee", Name: "coffee", DurationMin: 30, Importance: "low", Category: "life",
				PreferStart: "09:00", PreferEnd: "17:30"},
		},
	}
	r := mustSolve(t, in)
	var start string
	for _, it := range r.Items {
		if it.Source == SourceTask && it.RefID == "coffee" {
			start = it.Start
			for _, c := range it.ConstraintIDs {
				if c == "prefer:outside" {
					t.Fatalf("daytime hole exists but marked outside: %+v", it)
				}
			}
		}
	}
	// 08:00–09:00 在窗外且空着；窗内 09:00–12:00 有洞，任务必须落在洞里。
	if start < "09:00" || start >= "12:00" {
		t.Fatalf("window hole 09:00–12:00 should take the task, got start=%s items=%+v", start, r.Items)
	}
}

func TestPreferWindowFallsOutsideWhenFull(t *testing.T) {
	in := Input{
		Date:    "2026-09-21",
		Now:     "08:00",
		TZ:      "Asia/Shanghai",
		Params:  Params{MaxBlockMinutes: 120, MinHoleMinutes: 20, BreakMinutes: 15},
		Profile: Profile{Wake: "08:00", Sleep: "23:00", MinFreeMinutes: 0},
		Fixed: []FixedEvent{
			{ID: "all-day", Name: "block", Start: "08:00", DurationMin: 9*60 + 30}, // 08:00–17:30
		},
		Tasks: []Task{
			{ID: "coffee", Name: "coffee", DurationMin: 30, Importance: "low", Category: "life",
				PreferStart: "09:00", PreferEnd: "17:30"},
		},
	}
	r := mustSolve(t, in)
	found, outside := false, false
	for _, it := range r.Items {
		if it.Source != SourceTask || it.RefID != "coffee" {
			continue
		}
		found = true
		for _, c := range it.ConstraintIDs {
			if c == "prefer:outside" {
				outside = true
			}
		}
		if it.Start < "17:30" {
			t.Fatalf("expected outside window placement, got %s", it.Start)
		}
	}
	if !found || !outside {
		t.Fatalf("want coffee outside prefer window with tag, found=%v outside=%v", found, outside)
	}
}

func TestPreferWholeFallsBackToSplit(t *testing.T) {
	// 两段硬事把白天切成 40+40，任务 70 → 无整段，必须拆。
	in := Input{
		Date: "2026-09-21",
		Now:  "08:00",
		TZ:   "Asia/Shanghai",
		Params: Params{
			MaxBlockMinutes: 120,
			MinHoleMinutes:  20,
			BreakMinutes:    15,
		},
		Profile: Profile{
			Wake:           "08:00",
			Sleep:          "10:00",
			Meals:          nil,
			MinFreeMinutes: 0,
		},
		Fixed: []FixedEvent{
			{ID: "fx-mid", Name: "mid", Start: "08:40", DurationMin: 40, NeedCommute: false},
		},
		Tasks: []Task{
			{ID: "t-split", Name: "split", DurationMin: 70, Importance: "high", Category: "work", Intensity: "high"},
		},
	}
	r := mustSolve(t, in)
	var blocks []Item
	for _, it := range r.Items {
		if it.Source == SourceTask && it.RefID == "t-split" {
			blocks = append(blocks, it)
		}
	}
	if len(blocks) < 2 {
		t.Fatalf("want split into >=2 blocks when no whole hole, got %d: %+v", len(blocks), blocks)
	}
	total := 0
	for _, b := range blocks {
		s, _ := ParseClock(b.Start)
		e, _ := ParseClock(b.End)
		total += e - s
	}
	if total != 70 {
		t.Fatalf("placed %d min want 70", total)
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

package schedule

import (
	"fmt"
	"sort"
)

type parsedFixed struct {
	id, name    string
	start, end  int
	needCommute bool
}

type parsedTask struct {
	Task
	deadline             *int
	preferStart, preferEnd int // 0,0 = 无软窗；半开 [preferStart, preferEnd)
	hasPrefer              bool
}

type parsedMeal struct {
	id         string
	start, end int
}

type parsedPeak struct {
	start, end, score int
}

type placed struct {
	source                 string
	refID                  string
	start, end             int
	blockIndex, blockCount int
	reasonTag              string
	constraintIDs          []string
}

type parsedInput struct {
	date   string
	now    int
	tz     string
	params Params
	wake   int
	sleep  int
	meals  []parsedMeal
	peaks  []parsedPeak
	sport  *Interval
	fixed  []parsedFixed
	tasks  []parsedTask
}

// Solve is the public P0 API. No context, no natural-language params, no wall clock.
func Solve(in Input) (Result, error) {
	p, err := parseInput(in)
	if err != nil {
		return Result{}, err
	}

	protect, conflicts := protectAndConflicts(p)
	if len(conflicts) > 0 {
		return Result{
			Status:     StatusChooseOne,
			Items:      toItems(protect),
			GapMinutes: 0,
			Conflicts:  conflicts,
		}, nil
	}

	baseA := buildAvailable(p, nil)
	ordered := orderTasks(p.tasks, p.now, baseA, p.params, p.peaks)

	taskItems := placeTasks(baseA, ordered, p.params, p.peaks)
	// S-4 P0: re-place all tasks after inserting rest cuts (deterministic;
	// spec "local refill" is deferred).
	rests := planRests(taskItems, p.tasks, p.params)
	if len(rests) > 0 {
		a2 := buildAvailable(p, rests)
		taskItems = placeTasks(a2, ordered, p.params, p.peaks)
		protect = append(protect, restItems(rests)...)
	}

	gap := gapMinutes(p.tasks, taskItems)
	status := StatusOK
	if gap > 0 {
		status = StatusOverflow
	}

	items := append(protect, taskItems...)
	return Result{
		Status:     status,
		Items:      toItems(items),
		GapMinutes: gap,
		Conflicts:  []string{},
	}, nil
}

func parseInput(in Input) (parsedInput, error) {
	if in.TZ == "" {
		return parsedInput{}, fmt.Errorf("tz is empty")
	}
	if in.Date == "" {
		return parsedInput{}, fmt.Errorf("date is empty")
	}
	now, err := ParseClock(in.Now)
	if err != nil {
		return parsedInput{}, err
	}
	wake, err := ParseClock(in.Profile.Wake)
	if err != nil {
		return parsedInput{}, err
	}
	sleep, err := ParseClock(in.Profile.Sleep)
	if err != nil {
		return parsedInput{}, err
	}
	if sleep <= wake {
		return parsedInput{}, fmt.Errorf("sleep is not after wake")
	}

	out := parsedInput{
		date:   in.Date,
		now:    now,
		tz:     in.TZ,
		params: applyParamDefaults(in.Params),
		wake:   wake,
		sleep:  sleep,
	}

	for _, m := range in.Profile.Meals {
		if m.ID == "" {
			return parsedInput{}, fmt.Errorf("meal id is empty")
		}
		s, err := ParseClock(m.Start)
		if err != nil {
			return parsedInput{}, err
		}
		e, err := ParseClock(m.End)
		if err != nil {
			return parsedInput{}, err
		}
		if e <= s {
			return parsedInput{}, fmt.Errorf("meal %s ends before it starts", m.ID)
		}
		out.meals = append(out.meals, parsedMeal{id: m.ID, start: s, end: e})
	}

	for _, pk := range in.Profile.Peaks {
		s, err := ParseClock(pk.Start)
		if err != nil {
			return parsedInput{}, err
		}
		e, err := ParseClock(pk.End)
		if err != nil {
			return parsedInput{}, err
		}
		if e <= s {
			return parsedInput{}, fmt.Errorf("peak ends before it starts")
		}
		out.peaks = append(out.peaks, parsedPeak{start: s, end: e, score: pk.Score})
	}

	if in.Profile.Sport != nil {
		s, err := ParseClock(in.Profile.Sport.Start)
		if err != nil {
			return parsedInput{}, err
		}
		e, err := ParseClock(in.Profile.Sport.End)
		if err != nil {
			return parsedInput{}, err
		}
		if e <= s {
			return parsedInput{}, fmt.Errorf("sport ends before it starts")
		}
		out.sport = &Interval{Start: s, End: e, ID: "sport"}
	}

	for _, fx := range in.Fixed {
		if fx.ID == "" {
			return parsedInput{}, fmt.Errorf("fixed id is empty")
		}
		if fx.DurationMin <= 0 {
			return parsedInput{}, fmt.Errorf("fixed %s duration <= 0", fx.ID)
		}
		s, err := ParseClock(fx.Start)
		if err != nil {
			return parsedInput{}, err
		}
		out.fixed = append(out.fixed, parsedFixed{
			id:          fx.ID,
			name:        fx.Name,
			start:       s,
			end:         s + fx.DurationMin,
			needCommute: fx.NeedCommute,
		})
	}

	for _, t := range in.Tasks {
		if t.ID == "" {
			return parsedInput{}, fmt.Errorf("task id is empty")
		}
		if t.DurationMin <= 0 {
			return parsedInput{}, fmt.Errorf("task %s duration <= 0", t.ID)
		}
		pt := parsedTask{Task: t}
		if t.Deadline != nil && *t.Deadline != "" {
			d, err := ParseClock(*t.Deadline)
			if err != nil {
				return parsedInput{}, err
			}
			pt.deadline = &d
		}
		if t.PreferStart != "" || t.PreferEnd != "" {
			if t.PreferStart == "" || t.PreferEnd == "" {
				return parsedInput{}, fmt.Errorf("task %s preferStart/preferEnd must both be set", t.ID)
			}
			ps, err := ParseClock(t.PreferStart)
			if err != nil {
				return parsedInput{}, err
			}
			pe, err := ParseClock(t.PreferEnd)
			if err != nil {
				return parsedInput{}, err
			}
			if pe <= ps {
				return parsedInput{}, fmt.Errorf("task %s preferEnd is not after preferStart", t.ID)
			}
			pt.preferStart, pt.preferEnd, pt.hasPrefer = ps, pe, true
		}
		out.tasks = append(out.tasks, pt)
	}
	return out, nil
}

func protectAndConflicts(p parsedInput) ([]placed, []string) {
	var items []placed
	for _, m := range p.meals {
		items = append(items, placed{
			source:        SourceProtect,
			refID:         m.id,
			start:         m.start,
			end:           m.end,
			blockIndex:    1,
			blockCount:    1,
			reasonTag:     "meal",
			constraintIDs: []string{"protect:" + m.id},
		})
	}
	if p.sport != nil {
		items = append(items, placed{
			source:        SourceProtect,
			refID:         "sport",
			start:         p.sport.Start,
			end:           p.sport.End,
			blockIndex:    1,
			blockCount:    1,
			reasonTag:     "sport",
			constraintIDs: []string{"protect:sport"},
		})
	}

	var conflicts []string
	for i := 0; i < len(p.fixed); i++ {
		for j := i + 1; j < len(p.fixed); j++ {
			a := Interval{Start: p.fixed[i].start, End: p.fixed[i].end}
			b := Interval{Start: p.fixed[j].start, End: p.fixed[j].end}
			if overlap(a, b) {
				conflicts = appendUnique(conflicts, p.fixed[i].id)
				conflicts = appendUnique(conflicts, p.fixed[j].id)
			}
		}
	}
	sort.Strings(conflicts)

	for _, fx := range p.fixed {
		items = append(items, placed{
			source:        SourceFixed,
			refID:         fx.id,
			start:         fx.start,
			end:           fx.end,
			blockIndex:    1,
			blockCount:    1,
			reasonTag:     "fixed",
			constraintIDs: []string{"fixed:" + fx.id},
		})
		outb, ret := commuteWindows(p, fx)
		if outb.Len() > 0 {
			items = append(items, placed{
				source:        SourceProtect,
				refID:         fx.id,
				start:         outb.Start,
				end:           outb.End,
				blockIndex:    1,
				blockCount:    1,
				reasonTag:     "commute",
				constraintIDs: []string{"fixed:" + fx.id},
			})
		}
		if ret.Len() > 0 {
			items = append(items, placed{
				source:        SourceProtect,
				refID:         fx.id,
				start:         ret.Start,
				end:           ret.End,
				blockIndex:    1,
				blockCount:    1,
				reasonTag:     "commute-return",
				constraintIDs: []string{"fixed:" + fx.id},
			})
		}
	}
	return items, conflicts
}

func commuteWindows(p parsedInput, fx parsedFixed) (outbound, ret Interval) {
	if !fx.needCommute {
		return Interval{}, Interval{}
	}
	cm := p.params.CommuteMinutes
	os := fx.start - cm
	if os < p.wake {
		os = p.wake
	}
	if os < fx.start {
		outbound = Interval{Start: os, End: fx.start, ID: fx.id}
	}
	horizon := specReturnCommuteHorizonMinutes()
	next := nextArrangement(p, fx.end, fx.id)
	if next >= 0 && next <= fx.end+horizon {
		re := fx.end + cm
		if re > p.sleep {
			re = p.sleep
		}
		if re > fx.end {
			ret = Interval{Start: fx.end, End: re, ID: fx.id}
		}
	}
	return outbound, ret
}

func nextArrangement(p parsedInput, after int, selfID string) int {
	next := -1
	consider := func(start int) {
		if start < after {
			return
		}
		if next < 0 || start < next {
			next = start
		}
	}
	for _, fx := range p.fixed {
		if fx.id == selfID {
			continue
		}
		consider(fx.start)
	}
	for _, m := range p.meals {
		consider(m.start)
	}
	return next
}

func buildAvailable(p parsedInput, extraCuts []Interval) []Interval {
	A := []Interval{{Start: p.wake, End: p.sleep}}
	if p.now > p.wake {
		A = Subtract(A, []Interval{{Start: p.wake, End: p.now}})
	}
	var cuts []Interval
	for _, m := range p.meals {
		cuts = append(cuts, Interval{Start: m.start, End: m.end, ID: m.id})
	}
	if p.sport != nil {
		cuts = append(cuts, *p.sport)
	}
	for _, fx := range p.fixed {
		cuts = append(cuts, Interval{Start: fx.start, End: fx.end, ID: fx.id})
		outb, ret := commuteWindows(p, fx)
		if outb.Len() > 0 {
			cuts = append(cuts, outb)
		}
		if ret.Len() > 0 {
			cuts = append(cuts, ret)
		}
	}
	cuts = append(cuts, extraCuts...)
	return Subtract(A, cuts)
}

func orderTasks(tasks []parsedTask, now int, A []Interval, params Params, peaks []parsedPeak) []parsedTask {
	var level3, level45 []parsedTask
	for _, t := range tasks {
		if t.ExplicitDeadline {
			level3 = append(level3, t)
		} else {
			level45 = append(level45, t)
		}
	}
	sortTasks(level3, now, A, params, peaks)
	sortTasks(level45, now, A, params, peaks)
	return append(level3, level45...)
}

func sortTasks(tasks []parsedTask, now int, A []Interval, params Params, peaks []parsedPeak) {
	sort.SliceStable(tasks, func(i, j int) bool {
		wi := importanceWeight(tasks[i].Importance)
		wj := importanceWeight(tasks[j].Importance)
		if wi != wj {
			return wi > wj
		}
		// Smaller remaining window ranks first; equivalent order to 1/(hours+1).
		ui := windowMinutes(tasks[i], now)
		uj := windowMinutes(tasks[j], now)
		if ui != uj {
			return ui < uj
		}
		ei := efficiencyScore(tasks[i], A, params, peaks)
		ej := efficiencyScore(tasks[j], A, params, peaks)
		if ei != ej {
			return ei > ej
		}
		// P0 tie-break: id only (no fragment search).
		return tasks[i].ID < tasks[j].ID
	})
}

func windowMinutes(t parsedTask, now int) int {
	if t.deadline == nil {
		return unboundedWindowMinutes
	}
	w := *t.deadline - now
	if w < 0 {
		return 0
	}
	return w
}

func efficiencyScore(t parsedTask, A []Interval, params Params, peaks []parsedPeak) int {
	if len(peaks) == 0 {
		return 0
	}
	workA := A
	if t.deadline != nil {
		workA = clipAfter(A, *t.deadline)
	}
	slot, ok := leftmostTake(workA, t.DurationMin, params.MaxBlockMinutes)
	if !ok {
		return 0
	}
	best := 0
	for _, pk := range peaks {
		if slot.Start >= pk.start && slot.Start < pk.end && pk.score > best {
			best = pk.score
		}
	}
	return best
}

func placeTasks(A []Interval, tasks []parsedTask, params Params, peaks []parsedPeak) []placed {
	cur := append([]Interval(nil), A...)
	var out []placed
	for _, t := range tasks {
		workA := cur
		if t.deadline != nil {
			workA = clipAfter(cur, *t.deadline)
		}
		preferA := workA
		if t.hasPrefer {
			preferA = clipToWindow(workA, t.preferStart, t.preferEnd)
		}
		remaining := t.DurationMin
		var chunks []Interval
		var outside []bool
		// 先在软窗内排；排不下的剩余再落到全日 workA，并标记 prefer:outside。
		placePhase := func(pool []Interval, markOutside bool) {
			for remaining > 0 {
				need := remaining
				if need > params.MaxBlockMinutes {
					need = params.MaxBlockMinutes
				}
				slot, ok := leftmostFit(pool, need, params.MinHoleMinutes)
				if !ok {
					slot, ok = leftmostTake(pool, need, params.MaxBlockMinutes)
				}
				if !ok {
					return
				}
				chunks = append(chunks, slot)
				outside = append(outside, markOutside)
				cur = Subtract(cur, []Interval{slot})
				workA = Subtract(workA, []Interval{slot})
				preferA = Subtract(preferA, []Interval{slot})
				pool = Subtract(pool, []Interval{slot})
				remaining -= slot.Len()
			}
		}
		if t.hasPrefer {
			placePhase(preferA, false)
			if remaining > 0 {
				placePhase(workA, true)
			}
		} else {
			placePhase(workA, false)
		}
		n := len(chunks)
		for i, ch := range chunks {
			ids := taskConstraints(t, ch.Start, peaks)
			if outside[i] {
				ids = append(ids, "prefer:outside")
			}
			out = append(out, placed{
				source:        SourceTask,
				refID:         t.ID,
				start:         ch.Start,
				end:           ch.End,
				blockIndex:    i + 1,
				blockCount:    n,
				reasonTag:     taskReason(t),
				constraintIDs: ids,
			})
		}
	}
	return out
}

// leftmostFit 找能完整放下 need 的最早空档；Len < minHole 的碎洞跳过（不新开段）。
func leftmostFit(A []Interval, need, minHole int) (Interval, bool) {
	if need <= 0 {
		return Interval{}, false
	}
	A = Merge(A)
	for _, iv := range A {
		n := iv.Len()
		if n < minHole {
			continue
		}
		if n < need {
			continue
		}
		return Interval{Start: iv.Start, End: iv.Start + need}, true
	}
	return Interval{}, false
}

// leftmostTake occupies the earliest remaining fragment, up to need and maxBlock.
// Used only when no whole hole fits (split fallback). Tiny holes are allowed here.
func leftmostTake(A []Interval, need, maxBlock int) (Interval, bool) {
	if need <= 0 || maxBlock <= 0 {
		return Interval{}, false
	}
	A = Merge(A)
	for _, iv := range A {
		n := iv.Len()
		if n <= 0 {
			continue
		}
		if n > need {
			n = need
		}
		if n > maxBlock {
			n = maxBlock
		}
		return Interval{Start: iv.Start, End: iv.Start + n}, true
	}
	return Interval{}, false
}

func taskReason(t parsedTask) string {
	if t.ExplicitDeadline {
		return "deadline"
	}
	return "fill"
}

func taskConstraints(t parsedTask, start int, peaks []parsedPeak) []string {
	var ids []string
	if t.deadline != nil {
		ids = append(ids, "deadline:"+t.ID)
	}
	noon, _ := ParseClock("12:00")
	for _, pk := range peaks {
		if start >= pk.start && start < pk.end && pk.start < noon {
			ids = append(ids, "peak:morning")
			break
		}
	}
	return ids
}

func planRests(items []placed, tasks []parsedTask, params Params) []Interval {
	byID := make(map[string]parsedTask, len(tasks))
	for _, t := range tasks {
		byID[t.ID] = t
	}
	cp := append([]placed(nil), items...)
	sort.SliceStable(cp, func(i, j int) bool {
		if cp[i].start != cp[j].start {
			return cp[i].start < cp[j].start
		}
		return cp[i].refID < cp[j].refID
	})
	var rests []Interval
	streakHigh, streakLight := 0, 0
	prevEnd := -1
	for i, it := range cp {
		if it.source != SourceTask {
			continue
		}
		t, ok := byID[it.refID]
		if !ok {
			continue
		}
		if prevEnd != it.start {
			streakHigh, streakLight = 0, 0
		}
		dur := it.end - it.start
		high := isHighIntensity(t.Task)
		if high {
			streakHigh += dur
			streakLight = 0
		} else {
			streakLight += dur
			streakHigh = 0
		}
		th := params.LightBreakAfterMinutes
		if high {
			th = params.BreakAfterMinutes
		}
		streak := streakLight
		if high {
			streak = streakHigh
		}
		prevEnd = it.end
		if streak < th {
			continue
		}
		nextTask := nextContiguousTask(cp, i, it.end)
		if !nextTask {
			streakHigh, streakLight = 0, 0
			continue
		}
		rs, re := it.end, it.end+params.BreakMinutes
		rests = append(rests, Interval{Start: rs, End: re, ID: "rest"})
		streakHigh, streakLight = 0, 0
		prevEnd = re
	}
	return Merge(rests)
}

func nextContiguousTask(items []placed, i, end int) bool {
	for j := i + 1; j < len(items); j++ {
		if items[j].source != SourceTask {
			continue
		}
		return items[j].start == end
	}
	return false
}

func restItems(rests []Interval) []placed {
	var out []placed
	for i, r := range rests {
		out = append(out, placed{
			source:        SourceProtect,
			refID:         fmt.Sprintf("rest-%d", i+1),
			start:         r.Start,
			end:           r.End,
			blockIndex:    1,
			blockCount:    1,
			reasonTag:     "break",
			constraintIDs: []string{"protect:break"},
		})
	}
	return out
}

func gapMinutes(tasks []parsedTask, items []placed) int {
	placedDur := make([]int, len(tasks))
	indexOf := make(map[string]int, len(tasks))
	for i, t := range tasks {
		indexOf[t.ID] = i
	}
	for _, it := range items {
		if it.source != SourceTask {
			continue
		}
		idx, ok := indexOf[it.refID]
		if !ok {
			continue
		}
		placedDur[idx] += it.end - it.start
	}
	gap := 0
	for i, t := range tasks {
		left := t.DurationMin - placedDur[i]
		if left > 0 {
			gap += left
		}
	}
	return gap
}

func toItems(in []placed) []Item {
	out := make([]Item, 0, len(in))
	for _, p := range in {
		ids := p.constraintIDs
		if ids == nil {
			ids = []string{}
		}
		out = append(out, Item{
			Source:        p.source,
			RefID:         p.refID,
			Start:         FormatClock(p.start),
			End:           FormatClock(p.end),
			BlockIndex:    p.blockIndex,
			BlockCount:    p.blockCount,
			ReasonTag:     p.reasonTag,
			ConstraintIDs: ids,
		})
	}
	return out
}

func appendUnique(dst []string, id string) []string {
	for _, x := range dst {
		if x == id {
			return dst
		}
	}
	return append(dst, id)
}

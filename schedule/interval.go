package schedule

import "sort"

// Interval is a half-open minute range [Start, End).
type Interval struct {
	Start int
	End   int
	ID    string
}

func (iv Interval) Len() int {
	if iv.End <= iv.Start {
		return 0
	}
	return iv.End - iv.Start
}

func sortIntervals(in []Interval) {
	sort.SliceStable(in, func(i, j int) bool {
		if in[i].Start != in[j].Start {
			return in[i].Start < in[j].Start
		}
		if in[i].End != in[j].End {
			return in[i].End < in[j].End
		}
		return in[i].ID < in[j].ID
	})
}

// Merge unions overlapping or adjacent intervals. Order is start, end, id.
func Merge(in []Interval) []Interval {
	if len(in) == 0 {
		return nil
	}
	cp := append([]Interval(nil), in...)
	sortIntervals(cp)
	out := []Interval{{Start: cp[0].Start, End: cp[0].End, ID: cp[0].ID}}
	for _, iv := range cp[1:] {
		if iv.End <= iv.Start {
			continue
		}
		last := &out[len(out)-1]
		if iv.Start <= last.End {
			if iv.End > last.End {
				last.End = iv.End
			}
			continue
		}
		out = append(out, Interval{Start: iv.Start, End: iv.End, ID: iv.ID})
	}
	return out
}

func subtractOne(b, c Interval) []Interval {
	if c.End <= b.Start || c.Start >= b.End || c.End <= c.Start {
		if b.End <= b.Start {
			return nil
		}
		return []Interval{{Start: b.Start, End: b.End, ID: b.ID}}
	}
	var out []Interval
	if c.Start > b.Start {
		out = append(out, Interval{Start: b.Start, End: c.Start, ID: b.ID})
	}
	if c.End < b.End {
		out = append(out, Interval{Start: c.End, End: b.End, ID: b.ID})
	}
	return out
}

// Subtract removes cuts from base. Both are half-open minute intervals.
func Subtract(base, cuts []Interval) []Interval {
	cur := Merge(base)
	if len(cur) == 0 {
		return nil
	}
	for _, c := range Merge(cuts) {
		var next []Interval
		for _, b := range cur {
			next = append(next, subtractOne(b, c)...)
		}
		cur = next
	}
	return Merge(cur)
}

func overlap(a, b Interval) bool {
	return a.Start < b.End && b.Start < a.End
}

func clipAfter(A []Interval, from int) []Interval {
	return Subtract(A, []Interval{{Start: from, End: minutesPerDay + minutesPerDay}})
}

// clipToWindow keeps the half-open intersection of A with [lo, hi).
func clipToWindow(A []Interval, lo, hi int) []Interval {
	if hi <= lo {
		return nil
	}
	return Subtract(A, []Interval{
		{Start: 0, End: lo},
		{Start: hi, End: minutesPerDay + minutesPerDay},
	})
}

package schedule

import (
	"encoding/json"
	"sort"
)

// Marshal emits stable JSON: struct field order, items by start then end then refId.
func Marshal(r Result) ([]byte, error) {
	items := append([]Item(nil), r.Items...)
	sort.SliceStable(items, func(i, j int) bool {
		si, ei := itemBounds(items[i])
		sj, ej := itemBounds(items[j])
		if si != sj {
			return si < sj
		}
		if ei != ej {
			return ei < ej
		}
		return items[i].RefID < items[j].RefID
	})
	for i := range items {
		ids := append([]string(nil), items[i].ConstraintIDs...)
		sort.Strings(ids)
		if ids == nil {
			ids = []string{}
		}
		items[i].ConstraintIDs = ids
	}
	conflicts := append([]string(nil), r.Conflicts...)
	sort.Strings(conflicts)
	if items == nil {
		items = []Item{}
	}
	if conflicts == nil {
		conflicts = []string{}
	}
	out := Result{
		Status:     r.Status,
		Items:      items,
		GapMinutes: r.GapMinutes,
		Conflicts:  conflicts,
	}
	return json.Marshal(out)
}

func itemBounds(it Item) (start, end int) {
	start, _ = ParseClock(it.Start)
	end, _ = ParseClock(it.End)
	return start, end
}

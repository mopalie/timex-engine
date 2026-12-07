# timex-engine

Deterministic daily scheduling engine written in pure Go (zero external dependencies).

`timex-engine` converts a structured day specification—sleep window, meals, energy peaks, fixed events (with optional commute buffers), and tasks with priorities, deadlines, soft preference windows, and contiguous-block preferences—into a canonical, reproducible schedule.

## Features

- **Zero external dependencies**: Standard library Go (`go 1.22+`) only.
- **Deterministic & canonical output**: Identical inputs always produce byte-for-byte identical JSON (`schedule.Marshal` sorts items, constraint IDs, and conflicts stably).
- **Rich scheduling constraints**:
  - Half-open minute interval algebra (`schedule.Interval`, `Merge`, `Subtract`).
  - Fixed events with commute buffers, meal protection windows, energy peak scoring, and break insertion.
  - `PreferWhole` + `MinHoleMinutes` to place contiguous work blocks first while falling back cleanly to split blocks when needed.
  - Soft daytime preference windows (`preferStart` / `preferEnd`) that prioritize desired hours before overflowing to remaining free slots.
  - Explicit statuses: `ok`, `choose_one`, and `overflow` with structured conflict reporting.

## Project Structure

```text
.
├── cmd/fixtures/      # CLI runner to solve a JSON fixture and emit canonical JSON
├── schedule/          # Core interval math, clock parser, solver, canonical marshaler, tests
└── testdata/          # Deterministic fixture scenarios (f1, f3, f4, f5, f6_prefer_whole)
```

## Quick Start

### Run tests

```bash
go test -v ./...
```

### Run against a fixture

```bash
go run ./cmd/fixtures testdata/f1.json
```

### Use as a Go library

```go
package main

import (
	"fmt"
	"github.com/mopalie/timex-engine/schedule"
)

func main() {
	var in schedule.Input
	// populate in.Date, in.Params, in.Profile, in.Fixed, in.Tasks ...
	res, err := schedule.Solve(in)
	if err != nil {
		panic(err)
	}
	out, err := schedule.Marshal(res)
	if err != nil {
		panic(err)
	}
	fmt.Println(string(out))
}
```

## License

MIT License. See [LICENSE](LICENSE).

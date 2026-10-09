package schedule

import (
	"reflect"
	"testing"
)

func TestIntervalSubtract(t *testing.T) {
	got := Subtract([]Interval{{Start: 0, End: 100}}, []Interval{{Start: 20, End: 30}})
	want := []Interval{{Start: 0, End: 20}, {Start: 30, End: 100}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Subtract [0,100)-[20,30): got %#v want %#v", got, want)
	}
}

func TestParseClock(t *testing.T) {
	got, err := ParseClock("07:00")
	if err != nil {
		t.Fatal(err)
	}
	if got != 420 {
		t.Fatalf("ParseClock(07:00)=%d want 420", got)
	}
}

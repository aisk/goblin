package object

import (
	"fmt"
	"math"
	"runtime"
	"testing"
)

func intBoundaries() []int64 {
	return []int64{
		0, 1, -1, 255, 256, -256, 1 << 31, -(1 << 31),
		smallBias - 1, -smallBias, smallBias, -smallBias - 1,
		math.MaxInt64, math.MinInt64, math.MaxInt64 - 1, math.MinInt64 + 1,
	}
}

func TestIntRepresentation(t *testing.T) {
	if smallSpan == 0 {
		t.Skip("no address space reserved on this platform")
	}
	for _, v := range intBoundaries() {
		o := NewInt(v)
		_, small := o.(*smallInt)
		if want := v >= -smallBias && v < smallBias; small != want {
			t.Errorf("NewInt(%d) small = %v, want %v", v, small, want)
		}
		if got, ok := AsInt(o); !ok || got != v {
			t.Errorf("AsInt(NewInt(%d)) = %d, %v", v, got, ok)
		}
		if got := o.(Integer).Int64(); got != v {
			t.Errorf("NewInt(%d).Int64() = %d", v, got)
		}
		if small && o != NewInt(v) {
			t.Errorf("two small boxes of %d differ", v)
		}
	}
}

func TestIntSurvivesGC(t *testing.T) {
	values := intBoundaries()
	for i := int64(-100000); i < 100000; i++ {
		values = append(values, i*7919)
	}
	boxed := make([]Object, len(values))
	for i, v := range values {
		boxed[i] = NewInt(v)
	}
	runtime.GC()
	runtime.GC()
	for i, v := range values {
		if got, _ := AsInt(boxed[i]); got != v {
			t.Fatalf("after GC: %d, want %d", got, v)
		}
	}
}

func TestIntBehavesTheSameInBothRepresentations(t *testing.T) {
	for _, v := range intBoundaries() {
		small := NewInt(v)
		big := Object(&bigInt{intValue(v)})
		if eq, _ := Equals(small, big); !eq {
			t.Errorf("%d: the two representations are unequal", v)
		}
		hs, _ := Hash(small)
		hb, _ := Hash(big)
		if hs != hb {
			t.Errorf("%d: hashes differ", v)
		}
		if inspect(small) != inspect(big) || fmt.Sprintf("%d %v", small, small) != fmt.Sprintf("%d %v", v, v) {
			t.Errorf("%d: printed as %s / %s / %d", v, inspect(small), inspect(big), small)
		}
		if c, err := Compare(small, big); err != nil || c != 0 {
			t.Errorf("%d: compare = %d, %v", v, c, err)
		}
	}
	// Equal big values in different cells are still one dict key.
	d := NewDict()
	if err := d.Set(&bigInt{math.MaxInt64}, True); err != nil {
		t.Fatal(err)
	}
	if got, ok, _ := d.Get(NewInt(math.MaxInt64)); !ok || got != True {
		t.Fatalf("dict lookup by an equal big Int = %v, %v", got, ok)
	}
}

// Without a reservation every Int is a *bigInt, and arithmetic still works.
func TestIntWithoutReservation(t *testing.T) {
	saved := smallSpan
	smallSpan = 0
	defer func() { smallSpan = saved }()
	o, err := Add(NewInt(40), NewInt(2))
	if _, isBig := o.(*bigInt); err != nil || !isBig || intOf(o) != 42 {
		t.Fatalf("40 + 2 = %v (%T), %v", o, o, err)
	}
	if eq, _ := Equals(NewInt(7), NewInt(7)); !eq {
		t.Fatal("7 != 7")
	}
}

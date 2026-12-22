package object

import (
	"math"
	"math/rand/v2"
	"strconv"
	"testing"
)

// TestDictMatchesModel runs random sets and removals against a reference
// that keeps entries in a plain slice, so growth past the unindexed size,
// compaction back under it, and keys that share a hash ("k1" and b"k1") are
// all crossed many times.
func TestDictMatchesModel(t *testing.T) {
	keys := []Object{NewInt(1), Float(1), Float(math.NaN()), Nil, Bool(true)}
	for i := range 24 {
		keys = append(keys, String("k"+strconv.Itoa(i)), Bytes("k"+strconv.Itoa(i)))
	}
	// Distinct groups of keys that are == to each other: 1 and 1.0, and
	// true, which compares equal to 1 as well.
	same := func(a, b Object) bool {
		if x, ok := a.(Float); ok && math.IsNaN(float64(x)) {
			y, ok := b.(Float)
			return ok && math.IsNaN(float64(y))
		}
		eq, err := Equals(a, b)
		return err == nil && eq
	}
	type entry struct{ key, value Object }
	rng := rand.New(rand.NewPCG(7, 11))
	for trial := range 300 {
		var d *Dict
		if trial%2 == 0 {
			d = NewDict()
		} else {
			d = NewDictCap(trial % 10)
		}
		var model []entry
		find := func(k Object) int {
			for i, e := range model {
				if same(e.key, k) {
					return i
				}
			}
			return -1
		}
		limit := 2 + rng.IntN(len(keys)-1)
		for step := range 200 {
			k := keys[rng.IntN(limit)]
			if rng.IntN(3) == 0 {
				_, ok, err := d.remove(k)
				i := find(k)
				if err != nil || ok != (i >= 0) {
					t.Fatalf("trial %d step %d: remove(%v) = %v, %v; model has it: %v", trial, step, k, ok, err, i >= 0)
				}
				if i >= 0 {
					model = append(model[:i], model[i+1:]...)
				}
			} else {
				v := NewInt(int64(step))
				if err := d.Set(k, v); err != nil {
					t.Fatal(err)
				}
				if i := find(k); i >= 0 {
					model[i].value = v
				} else {
					model = append(model, entry{k, v})
				}
			}
			got := d.Entries()
			if len(got) != len(model) || d.Len() != len(model) {
				t.Fatalf("trial %d step %d: %d entries, model %d", trial, step, len(got), len(model))
			}
			for i, e := range model {
				if !same(got[i].Key, e.key) || got[i].Value != e.value {
					t.Fatalf("trial %d step %d: entry %d is %v: %v, model %v: %v", trial, step, i, got[i].Key, got[i].Value, e.key, e.value)
				}
				v, ok, err := d.Get(e.key)
				if err != nil || !ok || v != e.value {
					t.Fatalf("trial %d step %d: Get(%v) = %v, %v, %v", trial, step, e.key, v, ok, err)
				}
			}
			if (d.index == nil) != (len(d.slots) <= smallDictMax) {
				t.Fatalf("trial %d step %d: %d slots, index %v", trial, step, len(d.slots), d.index != nil)
			}
		}
	}
}

func BenchmarkDictSmallRecord(b *testing.B) {
	keys := []Object{String("name"), String("age"), String("city"), String("score")}
	b.ReportAllocs()
	for b.Loop() {
		d := NewDictCap(len(keys))
		for i, k := range keys {
			_ = d.Set(k, NewInt(int64(i)))
		}
		for _, k := range keys {
			_, _, _ = d.Get(k)
		}
	}
}

package object

import (
	"math/rand/v2"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestStringBlocksEnabled(t *testing.T) {
	if !stringBlocks {
		t.Fatal("string blocks fell back to ordinary boxing on this runtime")
	}
}

func TestStringBlockSurvivesGC(t *testing.T) {
	objs := make([]Object, 0, 1000)
	raw := make([]string, 0, 1000)
	for i := range 2000 {
		want := "value-" + strconv.Itoa(i)
		o := MakeString(want)
		if i%2 == 0 {
			objs = append(objs, o)
		} else {
			// Keep only the Go string read out of the block.
			raw = append(raw, string(o.(String)))
		}
	}
	for range 3 {
		runtime.GC()
		_ = make([]byte, 1<<20)
	}
	for i, o := range objs {
		if want := "value-" + strconv.Itoa(2*i); o != String(want) {
			t.Fatalf("object %d reads %q, want %q", i, o, want)
		}
	}
	for i, s := range raw {
		if want := "value-" + strconv.Itoa(2*i+1); s != want {
			t.Fatalf("string %d reads %q, want %q", i, s, want)
		}
	}
}

func TestStringBlockIsString(t *testing.T) {
	o := ConcatString("ab", "cd")
	if o != Object(String("abcd")) {
		t.Fatal("block does not compare equal to an ordinary String")
	}
	h1, _ := Hash(o)
	h2, _ := Hash(String("abcd"))
	if h1 != h2 {
		t.Fatal("block hashes differently")
	}
	switch o.(type) {
	case String:
	default:
		t.Fatalf("type switch sees %T", o)
	}
	if CharString('é') != Object(String("é")) || CharString('a') != Object(String("a")) {
		t.Fatal("CharString")
	}
}

var (
	sinkObj Object
	partA   = "level=info user="
	partB   = "u42"
	longStr = "  level=info user=u42 ms=17  some more text to make it longer than one word  "
)

func BenchmarkConcatBoxed(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		sinkObj = String(partA + partB)
	}
}

func BenchmarkConcatBlock(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		sinkObj = ConcatString(partA, partB)
	}
}

func BenchmarkCharBoxed(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		for _, r := range longStr {
			sinkObj = String(string(r))
		}
	}
}

func BenchmarkCharBlock(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		for _, r := range longStr {
			sinkObj = CharString(r)
		}
	}
}

// Reading: the length and the first and last bytes of many strings boxed each
// way, scattered among other allocations as they would be in a program.
func benchRead(b *testing.B, box func(string) Object, padded, shuffled bool) {
	objs := make([]Object, 1<<18)
	pad := make([][]byte, 0, 1<<18)
	for i := range objs {
		objs[i] = box("key-" + strconv.Itoa(i) + "-suffix")
		if padded {
			pad = append(pad, make([]byte, 48))
		}
	}
	runtime.KeepAlive(pad)
	if shuffled {
		rand.New(rand.NewPCG(1, 2)).Shuffle(len(objs), func(i, j int) { objs[i], objs[j] = objs[j], objs[i] })
	}
	b.ResetTimer()
	n := 0
	for b.Loop() {
		for _, o := range objs {
			s := o.(String)
			n += len(s) + int(s[0]) + int(s[len(s)-1])
		}
	}
	runtime.KeepAlive(n)
}

func BenchmarkRead(b *testing.B) {
	boxed := func(s string) Object { return String(s) }
	for _, c := range []struct {
		name             string
		padded, shuffled bool
	}{{"dense", false, false}, {"padded", true, false}, {"shuffled", false, true}} {
		b.Run(c.name+"/boxed", func(b *testing.B) { benchRead(b, boxed, c.padded, c.shuffled) })
		b.Run(c.name+"/block", func(b *testing.B) { benchRead(b, MakeString, c.padded, c.shuffled) })
	}
}

func TestStringBlockBuildersMatchStrings(t *testing.T) {
	texts := []string{"", "a", "abc", "aaaa", "Hello, World", "ÉCOLE école", "a-b-c-", "--", "x"}
	for _, s := range texts {
		for _, old := range []string{"a", "-", "aa", "é", "zz"} {
			for _, nw := range []string{"", "b", "XYZ", "ü"} {
				for _, n := range []int{-1, 0, 1, 2, 5} {
					got := replaceString(s, old, nw, n)
					if want := strings.Replace(s, old, nw, n); got != Object(String(want)) {
						t.Errorf("replace(%q, %q, %q, %d) = %q, want %q", s, old, nw, n, got, want)
					}
				}
			}
		}
		if got, want := changeCase(s, true), strings.ToUpper(s); got != Object(String(want)) {
			t.Errorf("upper(%q) = %q, want %q", s, got, want)
		}
		if got, want := changeCase(s, false), strings.ToLower(s); got != Object(String(want)) {
			t.Errorf("lower(%q) = %q, want %q", s, got, want)
		}
		for _, sep := range []string{"", ", "} {
			for k := range len(texts) + 1 {
				if got, want := joinStrings(texts[:k], sep), strings.Join(texts[:k], sep); got != Object(String(want)) {
					t.Errorf("join(%q, %q) = %q, want %q", texts[:k], sep, got, want)
				}
			}
		}
	}
	for _, v := range []int64{0, -1, 42, -9223372036854775808, 9223372036854775807, 1 << 50} {
		got, err := Interpolate(String("n="), NewInt(v), String("!"))
		if want := "n=" + strconv.FormatInt(v, 10) + "!"; err != nil || got != Object(String(want)) {
			t.Errorf("Interpolate(%d) = %q, %v; want %q", v, got, err, want)
		}
	}
}

func TestBytesBlocks(t *testing.T) {
	if !bytesBlocks {
		t.Fatal("bytes blocks fell back to ordinary boxing on this runtime")
	}
	o := MakeBytes("hello")
	b, ok := o.(Bytes)
	if !ok || string(b) != "hello" || cap(b) != len(b) {
		t.Fatalf("MakeBytes reads %q (cap %d)", b, cap(b))
	}
	h1, _ := Hash(o)
	h2, _ := Hash(Bytes("hello"))
	if h1 != h2 {
		t.Fatal("block hashes differently")
	}
	if eq, err := Equals(o, Bytes("hello")); err != nil || !eq {
		t.Fatal("block does not equal an ordinary Bytes")
	}
	// Appending to a Bytes read out of a block must move it, never write
	// past the block.
	grown := append(b, '!')
	if string(b) != "hello" || string(grown) != "hello!" {
		t.Fatalf("append wrote into the block: %q, %q", b, grown)
	}
	runtime.GC()
	if e := MakeBytes(""); e.(Bytes) == nil || len(e.(Bytes)) != 0 {
		t.Fatal("empty Bytes")
	}
}

package object

import "unsafe"

// inlined is a value of type H allocated together with an array A that a
// slice inside H can point into, so that a small List, Dict or instance and
// its elements take one allocation instead of two. Both parts are ordinary
// typed memory: the GC scans the array as it would a separate one, and the
// slice's pointer into the same object keeps nothing alive that the object
// itself does not.
type inlined[H, A any] struct {
	head H
	buf  A
}

// InlineMax is the largest length AllocInline places in the same allocation
// as the head; a longer slice is allocated on its own.
const InlineMax = 8

// AllocInline allocates a zero H and a zeroed slice of n Es, in one
// allocation when n is at most InlineMax. The slice's capacity is the inline
// array's, so appending to it stays in place up to that size; past it,
// append moves the elements out as usual and the inline array goes unused.
// n == 0 gives an empty, non-nil slice without allocating one.
func AllocInline[H, E any](n int) (*H, []E) {
	switch {
	case n == 0:
		return new(H), []E{}
	case n == 1:
		return allocInlined[H, E, [1]E](n)
	case n == 2:
		return allocInlined[H, E, [2]E](n)
	case n <= 4:
		return allocInlined[H, E, [4]E](n)
	case n <= InlineMax:
		return allocInlined[H, E, [InlineMax]E](n)
	}
	return new(H), make([]E, n)
}

func allocInlined[H, E, A any](n int) (*H, []E) {
	x := new(inlined[H, A])
	var e E
	c := int(unsafe.Sizeof(x.buf) / unsafe.Sizeof(e))
	return &x.head, unsafe.Slice((*E)(unsafe.Pointer(&x.buf)), c)[:n]
}

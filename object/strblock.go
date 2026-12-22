package object

import (
	"strconv"
	"strings"
	"unicode/utf8"
	"unsafe"
)

// A String boxed the ordinary way costs two allocations: the bytes, then the
// 16-byte string header convTstring copies them into for the interface's data
// word. A string block puts both in one allocation:
//
//	[ ptr | len ][ bytes ... ]
//	   └──────────▲
//
// and the Object is assembled from String's itab and the block's address, so
// it is an ordinary String to everything that reads it: type switches, ==,
// assertions, methods. The block is allocated as []uint64 so that it is
// word-aligned and noscan. Its one pointer points into the block itself, so
// the GC never needs to follow it: an Object holding the block reaches it
// through the data word, and a Go string copied out of it keeps it alive
// through that interior pointer.
const stringHeaderSize = unsafe.Sizeof("")

// ifaceWords is the layout of a non-empty interface value.
type ifaceWords struct {
	tab  unsafe.Pointer
	data unsafe.Pointer
}

var (
	stringItab = func() unsafe.Pointer {
		var o Object = String("x")
		return (*ifaceWords)(unsafe.Pointer(&o)).tab
	}()
	// stringBlocks is set by init once a block has read back correctly.
	stringBlocks bool
)

func init() { stringBlocks = stringBlocksWork() }

// newStringBlock returns a String of n bytes together with those bytes, for
// the caller to fill before the String is shared. n must be positive.
func newStringBlock(n int) (Object, []byte) {
	if !stringBlocks {
		b := make([]byte, n)
		return String(unsafe.String(&b[0], n)), b
	}
	words := make([]uint64, (int(stringHeaderSize)+n+7)/8)
	base := unsafe.Pointer(&words[0])
	data := (*byte)(unsafe.Add(base, stringHeaderSize))
	*(*string)(base) = unsafe.String(data, n)
	o := ifaceWords{stringItab, base}
	return *(*Object)(unsafe.Pointer(&o)), unsafe.Slice(data, n)
}

// stringBlocksWork checks that an assembled block reads back as the String
// it should be; if this runtime lays interfaces out differently, strings are
// boxed the ordinary way.
func stringBlocksWork() bool {
	stringBlocks = true
	o, b := newStringBlock(3)
	copy(b, "abc")
	s, ok := o.(String)
	_, isHashable := o.(Hashable)
	return ok && isHashable && s == "abc" && len(s) == 3 && o.TypeName() == "String"
}

// MakeString boxes s in one allocation by copying it into a block.
func MakeString(s string) Object {
	if s == "" {
		return String("")
	}
	o, b := newStringBlock(len(s))
	copy(b, s)
	return o
}

// ConcatString boxes a+b in one allocation.
func ConcatString(a, b string) Object {
	n := len(a) + len(b)
	if n == 0 {
		return String("")
	}
	o, buf := newStringBlock(n)
	copy(buf[copy(buf, a):], b)
	return o
}

// asciiStrings holds the boxed one-character strings below U+0080, so that
// indexing and iterating ASCII text never allocates.
var asciiStrings = func() (t [utf8.RuneSelf]Object) {
	for i := range t {
		t[i] = String(string(rune(i)))
	}
	return
}()

// CharString boxes the one-character string of r.
func CharString(r rune) Object {
	if uint32(r) < utf8.RuneSelf {
		return asciiStrings[r]
	}
	o, b := newStringBlock(utf8.RuneLen(r))
	utf8.EncodeRune(b, r)
	return o
}

// repeatString boxes s repeated n times in one allocation; the caller has
// checked the size.
func repeatString(s string, n int) Object {
	if s == "" || n == 0 {
		return String("")
	}
	o, b := newStringBlock(len(s) * n)
	done := copy(b, s)
	for done < len(b) {
		done += copy(b[done:], b[:done])
	}
	return o
}

// MakeStringBytes boxes a copy of b in one allocation.
func MakeStringBytes(b []byte) Object {
	if len(b) == 0 {
		return String("")
	}
	o, buf := newStringBlock(len(b))
	copy(buf, b)
	return o
}

// joinStrings boxes parts joined by sep in one allocation.
func joinStrings(parts []string, sep string) Object {
	if len(parts) == 0 {
		return String("")
	}
	n := len(sep) * (len(parts) - 1)
	for _, p := range parts {
		n += len(p)
	}
	if n == 0 {
		return String("")
	}
	o, b := newStringBlock(n)
	done := copy(b, parts[0])
	for _, p := range parts[1:] {
		done += copy(b[done:], sep)
		done += copy(b[done:], p)
	}
	return o
}

// replaceString boxes s with the first n non-overlapping occurrences of old
// (all when n < 0) replaced by new, in one allocation. old is not empty.
func replaceString(s, old, new string, n int) Object {
	if m := strings.Count(s, old); n < 0 || m < n {
		n = m
	}
	if n == 0 {
		return String(s)
	}
	size := len(s) + n*(len(new)-len(old))
	if size == 0 {
		return String("")
	}
	o, b := newStringBlock(size)
	done := 0
	for range n {
		i := strings.Index(s, old)
		done += copy(b[done:], s[:i])
		done += copy(b[done:], new)
		s = s[i+len(old):]
	}
	copy(b[done:], s)
	return o
}

// changeCase boxes s in upper or lower case, in one allocation when s is
// ASCII; other text goes through the strings package.
func changeCase(s string, upper bool) Object {
	from, to := byte('A'), byte('a')
	if upper {
		from, to = 'a', 'A'
	}
	first := -1
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= utf8.RuneSelf {
			if upper {
				return String(strings.ToUpper(s))
			}
			return String(strings.ToLower(s))
		}
		if first < 0 && c >= from && c <= from+25 {
			first = i
		}
	}
	if first < 0 {
		return String(s)
	}
	o, b := newStringBlock(len(s))
	copy(b, s)
	for i := first; i < len(b); i++ {
		if c := b[i]; c >= from && c <= from+25 {
			b[i] = c - from + to
		}
	}
	return o
}

// appendText appends the text print shows for o: a String as it is, an Int
// without an intermediate Go string.
func appendText(b []byte, o Object) ([]byte, error) {
	switch v := o.(type) {
	case String:
		return append(b, v...), nil
	case Integer:
		return strconv.AppendInt(b, v.Int64(), 10), nil
	}
	s, err := o.ToString()
	if err != nil {
		return b, err
	}
	return append(b, s...), nil
}

// Bytes blocks are string blocks for Bytes: the slice header, with its
// capacity equal to its length, followed by the bytes. A Bytes is never
// written in place, so nothing ever appends into the header's capacity.
const bytesHeaderSize = unsafe.Sizeof([]byte(nil))

var (
	bytesItab = func() unsafe.Pointer {
		var o Object = Bytes("x")
		return (*ifaceWords)(unsafe.Pointer(&o)).tab
	}()
	// bytesBlocks is set by init once a block has read back correctly.
	bytesBlocks bool
	// emptyBytes is boxed once: boxing an empty but non-nil slice allocates.
	emptyBytes Object = Bytes{}
)

func init() { bytesBlocks = bytesBlocksWork() }

// newBytesBlock returns a Bytes of n bytes together with those bytes, for the
// caller to fill before the Bytes is shared. n must be positive.
func newBytesBlock(n int) (Object, []byte) {
	if !bytesBlocks {
		b := make([]byte, n)
		return Bytes(b), b
	}
	words := make([]uint64, (int(bytesHeaderSize)+n+7)/8)
	base := unsafe.Pointer(&words[0])
	data := unsafe.Slice((*byte)(unsafe.Add(base, bytesHeaderSize)), n)
	*(*[]byte)(base) = data
	o := ifaceWords{bytesItab, base}
	return *(*Object)(unsafe.Pointer(&o)), data
}

func bytesBlocksWork() bool {
	bytesBlocks = true
	o, b := newBytesBlock(3)
	copy(b, "abc")
	v, ok := o.(Bytes)
	_, isHashable := o.(Hashable)
	return ok && isHashable && string(v) == "abc" && len(v) == 3 && cap(v) == 3 && o.TypeName() == "Bytes"
}

// MakeBytes boxes a copy of b, of either kind of text, in one allocation.
func MakeBytes[T ~string | ~[]byte](b T) Object {
	if len(b) == 0 {
		return emptyBytes
	}
	o, buf := newBytesBlock(len(b))
	copy(buf, b)
	return o
}

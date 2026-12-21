package object

import (
	"fmt"
	"unsafe"
)

// An Int has two Go representations, both pointer-shaped so that storing one
// in an interface never allocates:
//
//   - *smallInt, for every value in [-smallBias, smallBias): the pointer
//     itself is the value, smallZero + v, an address inside a reservation of
//     address space (see reserveSmallInts) that is never read, written or
//     backed by memory. The GC ignores pointers outside its heap, and the
//     reservation keeps the heap from ever being placed there.
//   - *bigInt, for the rest: an ordinary heap cell.
//
// NewInt is the only constructor and always picks *smallInt when the value
// fits, so each in-range value has exactly one pointer and interface equality
// matches value equality for them. Two *bigInt cells holding the same value
// are different pointers: code comparing Objects must go through Equals,
// which every identity shortcut in this package falls back to.
//
// Integer is the sealed interface both satisfy, for type switches outside
// this package; hot paths use AsInt, which tests the two concrete types.
type Integer interface {
	Object
	Hashable
	MethodCaller
	// Int64 returns the value.
	Int64() int64
	ToChar(args CallArgs) (Object, error)
	integer()
}

type (
	// smallInt is never instantiated: only pointers into the reservation
	// exist. It has a size so that anything dereferencing one by mistake
	// (reflect.DeepEqual, say) faults instead of comparing empty structs.
	smallInt struct{ _ byte }
	bigInt   struct{ intValue }
)

var (
	_ Integer = (*smallInt)(nil)
	_ Integer = (*bigInt)(nil)
)

// smallZero is the address standing for 0; smallSpan is 2*smallBias, the
// number of values a *smallInt can hold (0 when no reservation was made).
// smallZero is kept as an unsafe.Pointer so that encoding is unsafe.Add, the
// sanctioned form of pointer arithmetic; it points outside the Go heap, so
// the GC ignores it.
var smallZero, smallBias, smallSpan = reserveSmallInts()

// smallRange is the largest reservation tried, in bytes and so in values;
// halved on failure down to minSmallRange.
const (
	smallRange    = 1 << 44
	minSmallRange = 1 << 32
)

func reserveSmallInts() (zero unsafe.Pointer, bias int64, span uint64) {
	if unsafe.Sizeof(uintptr(0)) < 8 {
		return nil, 0, 0
	}
	for size := uint64(smallRange); size >= minSmallRange; size /= 2 {
		if base, ok := reserveAddressSpace(uintptr(size)); ok {
			return unsafe.Add(base, size/2), int64(size / 2), size
		}
	}
	return nil, 0, 0
}

// NewInt boxes v without allocating when it is in the small range.
func NewInt(v int64) Object {
	if uint64(v+smallBias) < smallSpan {
		return (*smallInt)(unsafe.Add(smallZero, v))
	}
	return &bigInt{intValue(v)}
}

// AsInt returns o's value when it is an Int.
func AsInt(o Object) (int64, bool) {
	if p, ok := o.(*smallInt); ok {
		return p.Int64(), true
	}
	return asBigInt(o)
}

func asBigInt(o Object) (int64, bool) {
	if p, ok := o.(*bigInt); ok {
		return int64(p.intValue), true
	}
	return 0, false
}

// IsInt reports whether o is an Int.
func IsInt(o Object) bool {
	switch o.(type) {
	case *smallInt, *bigInt:
		return true
	}
	return false
}

func (p *smallInt) Int64() int64 { return int64(uintptr(unsafe.Pointer(p)) - uintptr(smallZero)) }
func (p *smallInt) v() intValue  { return intValue(p.Int64()) }
func (p *bigInt) Int64() int64   { return int64(p.intValue) }

func (*smallInt) integer() {}
func (*bigInt) integer()   {}

func (*smallInt) TypeName() string { return "Int" }
func (*bigInt) TypeName() string   { return "Int" }

// Format makes fmt print the value for every verb rather than the pointer.
func (p *smallInt) Format(f fmt.State, verb rune) { formatInt(f, verb, p.Int64()) }
func (p *bigInt) Format(f fmt.State, verb rune)   { formatInt(f, verb, p.Int64()) }

func formatInt(f fmt.State, verb rune, v int64) {
	fmt.Fprintf(f, fmt.FormatString(f, verb), v)
}

func (p *smallInt) ToBool() (bool, error)          { return p.v().ToBool() }
func (p *smallInt) String() string                 { return p.v().String() }
func (p *smallInt) ToString() (string, error)      { return p.v().ToString() }
func (p *smallInt) Equals(o Object) (bool, error)  { return p.v().Equals(o) }
func (p *smallInt) Compare(o Object) (int, error)  { return p.v().Compare(o) }
func (p *smallInt) Add(o Object) (Object, error)   { return p.v().Add(o) }
func (p *smallInt) Minus(o Object) (Object, error) { return p.v().Minus(o) }
func (p *smallInt) Multiply(o Object) (Object, error) {
	return p.v().Multiply(o)
}
func (p *smallInt) Divide(o Object) (Object, error) { return p.v().Divide(o) }
func (p *smallInt) Modulo(o Object) (Object, error) { return p.v().Modulo(o) }
func (*smallInt) SetIndex(Object, Object) (bool, error) {
	return false, nil
}
func (*smallInt) SetAttr(string, Object) (bool, error)   { return false, nil }
func (*smallInt) RAdd(Object) (Object, bool, error)      { return nil, false, nil }
func (*smallInt) RMinus(Object) (Object, bool, error)    { return nil, false, nil }
func (*smallInt) RMultiply(Object) (Object, bool, error) { return nil, false, nil }
func (*smallInt) RDivide(Object) (Object, bool, error)   { return nil, false, nil }
func (*smallInt) RModulo(Object) (Object, bool, error)   { return nil, false, nil }
func (p *smallInt) Iter() ([]Object, error)              { return p.v().Iter() }
func (p *smallInt) Index(i Object) (Object, error)       { return p.v().Index(i) }
func (p *smallInt) GetAttr(name string) (Object, error)  { return p.v().GetAttr(name) }
func (p *smallInt) Attributes() []string                 { return p.v().Attributes() }
func (p *smallInt) Hash() (uint64, error)                { return p.v().Hash() }
func (p *smallInt) ToChar(args CallArgs) (Object, error) { return p.v().ToChar(args) }
func (p *smallInt) CallMethod(name string, args CallArgs) (Object, bool, error) {
	return p.v().CallMethod(name, args)
}

// intOf returns the value of o, which the caller knows to be an Int.
func intOf(o Object) int64 {
	n, _ := AsInt(o)
	return n
}

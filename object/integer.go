package object

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"unicode"
	"unicode/utf8"
)

// intValue holds the behavior of an Int. The two representations of an Int
// (see intrepr.go) delegate to it, so the rules live in one place.
type intValue int64

func (i intValue) ToBool() (bool, error) { return i != 0, nil }

func (i intValue) String() string {
	return strconv.FormatInt(int64(i), 10)
}

func (i intValue) ToString() (string, error) { return i.String(), nil }

func (i intValue) Equals(other Object) (bool, error) {
	eq, _ := intEquals(int64(i), other)
	return eq, nil
}

func (i intValue) Compare(other Object) (int, error) {
	if c, ok := intCompare(int64(i), other); ok {
		if c == unordered {
			return 0, errUnordered()
		}
		return c, nil
	}
	return 0, NewOperandError(OpCompare, "Int", other)
}

func (i intValue) Add(other Object) (Object, error) {
	if result, ok, err := intAdd(int64(i), other); ok {
		return result, err
	}
	return nil, NewOperandError(OpAdd, "Int", other)
}

func (i intValue) Minus(other Object) (Object, error) {
	if result, ok, err := intMinus(int64(i), other); ok {
		return result, err
	}
	return nil, NewOperandError(OpSubtract, "Int", other)
}

func (i intValue) Multiply(other Object) (Object, error) {
	if result, ok, err := intMultiply(int64(i), other); ok {
		return result, err
	}
	return nil, NewOperandError(OpMultiply, "Int", other)
}

func (i intValue) Divide(other Object) (Object, error) {
	if result, ok, err := intDivide(int64(i), other); ok {
		return result, err
	}
	return nil, NewOperandError(OpDivide, "Int", other)
}

func (i intValue) Modulo(other Object) (Object, error) {
	if result, ok, err := intModulo(int64(i), other); ok {
		return result, err
	}
	return nil, NewOperandError(OpModulo, "Int", other)
}

// A named int64 type cannot embed NoAssignment and NoReflectedOps, so an Int
// declines assignment and the reflected operators itself.
func (i intValue) SetIndex(Object, Object) (bool, error)  { return false, nil }
func (i intValue) SetAttr(string, Object) (bool, error)   { return false, nil }
func (i intValue) RAdd(Object) (Object, bool, error)      { return nil, false, nil }
func (i intValue) RMinus(Object) (Object, bool, error)    { return nil, false, nil }
func (i intValue) RMultiply(Object) (Object, bool, error) { return nil, false, nil }
func (i intValue) RDivide(Object) (Object, bool, error)   { return nil, false, nil }
func (i intValue) RModulo(Object) (Object, bool, error)   { return nil, false, nil }

func (i intValue) Iter() ([]Object, error) {
	return nil, Unsupported("Int", ErrFmtNotIterable)
}

func (i intValue) Index(index Object) (Object, error) {
	return nil, Unsupported("Int", ErrFmtNotIndexable)
}

func (i intValue) GetAttr(name string) (Object, error) {
	if fn, ok := intMethods.bind(NewInt(int64(i)).(MethodCaller), name); ok {
		return fn, nil
	}
	return nil, NewAttributeError("Int has no attribute '%s'", name)
}

func (i intValue) Attributes() []string { return intMethods.attributes() }

var intMethods = newMethodTable("to_char")

// ToChar returns the one-character String whose code point is the receiver.
func (i intValue) ToChar(args CallArgs) (Object, error) {
	if err := RequireNoArgs("to_char", args); err != nil {
		return nil, err
	}
	if i < 0 || i > unicode.MaxRune {
		return nil, NewValueError("to_char() code point out of range: %d", int64(i))
	}
	if !utf8.ValidRune(rune(i)) {
		return nil, NewValueError("to_char() code point %d is not a Unicode scalar value", int64(i))
	}
	return String(string(rune(i))), nil
}

var IntConstructorFn = &Function{Name: "Int", Fn: IntConstructor}

func IntConstructor(args CallArgs) (Object, error) {
	ap := NewArgParser("Int", args)
	value := ap.AnyOr("value", NewInt(0))
	base, hasBase := ap.OptionalInt("base")
	if err := ap.Finish(); err != nil {
		return nil, err
	}
	if hasBase {
		if base < 2 || base > 36 {
			return nil, RangeArgumentError("Int", "base", 2, 36, int64(base))
		}
		text, ok := value.(String)
		if !ok {
			return nil, NewTypeError("Int() argument 'base' needs a String value, got %s", value.TypeName())
		}
		return parseInt(text, int(base), fmt.Sprintf(" with base %d", int64(base)))
	}
	switch v := value.(type) {
	case Integer:
		return v, nil
	case Float:
		f := float64(v)
		if math.IsNaN(f) {
			return nil, NewValueError("Int() cannot convert NaN")
		}
		// -2^63 and 2^63 are exact float64 values; the truncation of anything
		// in [-2^63, 2^63) fits in an int64.
		if f < math.MinInt64 || f >= -math.MinInt64 {
			return nil, NewOverflowError("Int() value out of range: %s", v.String())
		}
		return NewInt(int64(f)), nil
	case String:
		return parseInt(v, 10, "")
	case Bool:
		if bool(v) {
			return NewInt(1), nil
		}
		return NewInt(0), nil
	default:
		return nil, NewTypeError("Int() argument 'value' must be String, Int, Float or Bool, got %s", value.TypeName())
	}
}

// parseInt reads text as the digits of an Int in base, letters in either
// case, with an optional leading sign and nothing else: no prefix such as
// "0x", no underscores, no spaces. what is added to the error after "Int".
func parseInt(text String, base int, what string) (Object, error) {
	n, err := strconv.ParseInt(string(text), base, 64)
	if errors.Is(err, strconv.ErrRange) {
		return nil, NewOverflowError("Int() value out of range: %q", string(text))
	}
	if err != nil {
		return nil, NewValueError("Int() invalid literal for Int%s: %q", what, string(text))
	}
	return NewInt(n), nil
}

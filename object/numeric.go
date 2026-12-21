package object

import "math"

// The numeric helpers below hold Goblin's rules for the Integer/Float pairs in
// one place: an all-integer expression stays integer, a mixed one widens to
// float, division or modulo by either kind of zero raises
// ZeroDivisionError, and integer results that do not fit raise OverflowError.
// Both
// the operand types' own methods and the package-level operators call them —
// the operators would otherwise reach the very same code through an interface
// call, which is measurable in arithmetic-heavy loops.
//
// The bool reports whether the pair was numeric at all. When it is false the
// caller raises the type error itself, so each caller keeps naming the types
// the way it sees them.

// The cases of every switch below are ordered by frequency: a small Int
// costs one type comparison and a Float two, as before Int had two
// representations; a big Int, rare, comes last. The whole int-int and
// float-float paths stay in one function so that nothing is called on them.
func numericAdd(a, b Object) (Object, bool, error) {
	switch lhs := a.(type) {
	case *smallInt:
		x := lhs.Int64()
		switch rhs := b.(type) {
		case *smallInt:
			y := rhs.Int64()
			c, ok := CheckedAdd(x, y)
			if !ok {
				return nil, true, NewIntegerOverflow()
			}
			return NewInt(c), true, nil
		case Float:
			x := Float(x)
			return x + rhs, true, nil
		case *bigInt:
			y := rhs.Int64()
			c, ok := CheckedAdd(x, y)
			if !ok {
				return nil, true, NewIntegerOverflow()
			}
			return NewInt(c), true, nil
		}
	case Float:
		switch rhs := b.(type) {
		case Float:
			return lhs + rhs, true, nil
		case *smallInt:
			y := Float(rhs.Int64())
			return lhs + y, true, nil
		case *bigInt:
			y := Float(rhs.Int64())
			return lhs + y, true, nil
		}
	case *bigInt:
		return intAdd(lhs.Int64(), b)
	}
	return nil, false, nil
}

func intAdd(x int64, b Object) (Object, bool, error) {
	switch rhs := b.(type) {
	case *smallInt:
		y := rhs.Int64()
		c, ok := CheckedAdd(x, y)
		if !ok {
			return nil, true, NewIntegerOverflow()
		}
		return NewInt(c), true, nil
	case Float:
		x := Float(x)
		return x + rhs, true, nil
	case *bigInt:
		y := rhs.Int64()
		c, ok := CheckedAdd(x, y)
		if !ok {
			return nil, true, NewIntegerOverflow()
		}
		return NewInt(c), true, nil
	}
	return nil, false, nil
}

func numericMinus(a, b Object) (Object, bool, error) {
	switch lhs := a.(type) {
	case *smallInt:
		x := lhs.Int64()
		switch rhs := b.(type) {
		case *smallInt:
			y := rhs.Int64()
			c, ok := CheckedSub(x, y)
			if !ok {
				return nil, true, NewIntegerOverflow()
			}
			return NewInt(c), true, nil
		case Float:
			x := Float(x)
			return x - rhs, true, nil
		case *bigInt:
			y := rhs.Int64()
			c, ok := CheckedSub(x, y)
			if !ok {
				return nil, true, NewIntegerOverflow()
			}
			return NewInt(c), true, nil
		}
	case Float:
		switch rhs := b.(type) {
		case Float:
			return lhs - rhs, true, nil
		case *smallInt:
			y := Float(rhs.Int64())
			return lhs - y, true, nil
		case *bigInt:
			y := Float(rhs.Int64())
			return lhs - y, true, nil
		}
	case *bigInt:
		return intMinus(lhs.Int64(), b)
	}
	return nil, false, nil
}

func intMinus(x int64, b Object) (Object, bool, error) {
	switch rhs := b.(type) {
	case *smallInt:
		y := rhs.Int64()
		c, ok := CheckedSub(x, y)
		if !ok {
			return nil, true, NewIntegerOverflow()
		}
		return NewInt(c), true, nil
	case Float:
		x := Float(x)
		return x - rhs, true, nil
	case *bigInt:
		y := rhs.Int64()
		c, ok := CheckedSub(x, y)
		if !ok {
			return nil, true, NewIntegerOverflow()
		}
		return NewInt(c), true, nil
	}
	return nil, false, nil
}

func numericMultiply(a, b Object) (Object, bool, error) {
	switch lhs := a.(type) {
	case *smallInt:
		x := lhs.Int64()
		switch rhs := b.(type) {
		case *smallInt:
			y := rhs.Int64()
			c, ok := CheckedMul(x, y)
			if !ok {
				return nil, true, NewIntegerOverflow()
			}
			return NewInt(c), true, nil
		case Float:
			x := Float(x)
			return x * rhs, true, nil
		case *bigInt:
			y := rhs.Int64()
			c, ok := CheckedMul(x, y)
			if !ok {
				return nil, true, NewIntegerOverflow()
			}
			return NewInt(c), true, nil
		}
	case Float:
		switch rhs := b.(type) {
		case Float:
			return lhs * rhs, true, nil
		case *smallInt:
			y := Float(rhs.Int64())
			return lhs * y, true, nil
		case *bigInt:
			y := Float(rhs.Int64())
			return lhs * y, true, nil
		}
	case *bigInt:
		return intMultiply(lhs.Int64(), b)
	}
	return nil, false, nil
}

func intMultiply(x int64, b Object) (Object, bool, error) {
	switch rhs := b.(type) {
	case *smallInt:
		y := rhs.Int64()
		c, ok := CheckedMul(x, y)
		if !ok {
			return nil, true, NewIntegerOverflow()
		}
		return NewInt(c), true, nil
	case Float:
		x := Float(x)
		return x * rhs, true, nil
	case *bigInt:
		y := rhs.Int64()
		c, ok := CheckedMul(x, y)
		if !ok {
			return nil, true, NewIntegerOverflow()
		}
		return NewInt(c), true, nil
	}
	return nil, false, nil
}

func numericDivide(a, b Object) (Object, bool, error) {
	switch lhs := a.(type) {
	case *smallInt:
		x := lhs.Int64()
		switch rhs := b.(type) {
		case *smallInt:
			y := rhs.Int64()
			if y == 0 {
				return nil, true, NewZeroDivisionError("division by zero")
			}
			c, ok := CheckedDiv(x, y)
			if !ok {
				return nil, true, NewIntegerOverflow()
			}
			return NewInt(c), true, nil
		case Float:
			x := Float(x)
			if rhs == 0 {
				return nil, true, NewZeroDivisionError("division by zero")
			}
			return x / rhs, true, nil
		case *bigInt:
			y := rhs.Int64()
			if y == 0 {
				return nil, true, NewZeroDivisionError("division by zero")
			}
			c, ok := CheckedDiv(x, y)
			if !ok {
				return nil, true, NewIntegerOverflow()
			}
			return NewInt(c), true, nil
		}
	case Float:
		switch rhs := b.(type) {
		case Float:
			if rhs == 0 {
				return nil, true, NewZeroDivisionError("division by zero")
			}
			return lhs / rhs, true, nil
		case *smallInt:
			y := Float(rhs.Int64())
			if y == 0 {
				return nil, true, NewZeroDivisionError("division by zero")
			}
			return lhs / y, true, nil
		case *bigInt:
			y := Float(rhs.Int64())
			if y == 0 {
				return nil, true, NewZeroDivisionError("division by zero")
			}
			return lhs / y, true, nil
		}
	case *bigInt:
		return intDivide(lhs.Int64(), b)
	}
	return nil, false, nil
}

func intDivide(x int64, b Object) (Object, bool, error) {
	switch rhs := b.(type) {
	case *smallInt:
		y := rhs.Int64()
		if y == 0 {
			return nil, true, NewZeroDivisionError("division by zero")
		}
		c, ok := CheckedDiv(x, y)
		if !ok {
			return nil, true, NewIntegerOverflow()
		}
		return NewInt(c), true, nil
	case Float:
		x := Float(x)
		if rhs == 0 {
			return nil, true, NewZeroDivisionError("division by zero")
		}
		return x / rhs, true, nil
	case *bigInt:
		y := rhs.Int64()
		if y == 0 {
			return nil, true, NewZeroDivisionError("division by zero")
		}
		c, ok := CheckedDiv(x, y)
		if !ok {
			return nil, true, NewIntegerOverflow()
		}
		return NewInt(c), true, nil
	}
	return nil, false, nil
}

func numericModulo(a, b Object) (Object, bool, error) {
	switch lhs := a.(type) {
	case *smallInt:
		x := lhs.Int64()
		switch rhs := b.(type) {
		case *smallInt:
			y := rhs.Int64()
			if y == 0 {
				return nil, true, NewZeroDivisionError("modulo by zero")
			}
			return NewInt(x % y), true, nil
		case Float:
			x := Float(x)
			if rhs == 0 {
				return nil, true, NewZeroDivisionError("modulo by zero")
			}
			return Float(math.Mod(float64(x), float64(rhs))), true, nil
		case *bigInt:
			y := rhs.Int64()
			if y == 0 {
				return nil, true, NewZeroDivisionError("modulo by zero")
			}
			return NewInt(x % y), true, nil
		}
	case Float:
		switch rhs := b.(type) {
		case Float:
			if rhs == 0 {
				return nil, true, NewZeroDivisionError("modulo by zero")
			}
			return Float(math.Mod(float64(lhs), float64(rhs))), true, nil
		case *smallInt:
			y := Float(rhs.Int64())
			if y == 0 {
				return nil, true, NewZeroDivisionError("modulo by zero")
			}
			return Float(math.Mod(float64(lhs), float64(y))), true, nil
		case *bigInt:
			y := Float(rhs.Int64())
			if y == 0 {
				return nil, true, NewZeroDivisionError("modulo by zero")
			}
			return Float(math.Mod(float64(lhs), float64(y))), true, nil
		}
	case *bigInt:
		return intModulo(lhs.Int64(), b)
	}
	return nil, false, nil
}

func intModulo(x int64, b Object) (Object, bool, error) {
	switch rhs := b.(type) {
	case *smallInt:
		y := rhs.Int64()
		if y == 0 {
			return nil, true, NewZeroDivisionError("modulo by zero")
		}
		return NewInt(x % y), true, nil
	case Float:
		x := Float(x)
		if rhs == 0 {
			return nil, true, NewZeroDivisionError("modulo by zero")
		}
		return Float(math.Mod(float64(x), float64(rhs))), true, nil
	case *bigInt:
		y := rhs.Int64()
		if y == 0 {
			return nil, true, NewZeroDivisionError("modulo by zero")
		}
		return NewInt(x % y), true, nil
	}
	return nil, false, nil
}

// numericEquals reports whether two numbers are equal, and false for its second
// result when either operand is not a number. IEEE 754 semantics: NaN equals
// nothing, including itself.
func numericEquals(a, b Object) (bool, bool) {
	switch lhs := a.(type) {
	case *smallInt:
		x := lhs.Int64()
		switch rhs := b.(type) {
		case *smallInt:
			y := rhs.Int64()
			return x == y, true
		case Float:
			x := Float(x)
			return x == rhs, true
		case *bigInt:
			y := rhs.Int64()
			return x == y, true
		}
	case Float:
		switch rhs := b.(type) {
		case Float:
			return lhs == rhs, true
		case *smallInt:
			y := Float(rhs.Int64())
			return lhs == y, true
		case *bigInt:
			y := Float(rhs.Int64())
			return lhs == y, true
		}
	case *bigInt:
		return intEquals(lhs.Int64(), b)
	}
	return false, false
}

func intEquals(x int64, b Object) (bool, bool) {
	switch rhs := b.(type) {
	case *smallInt:
		y := rhs.Int64()
		return x == y, true
	case Float:
		x := Float(x)
		return x == rhs, true
	case *bigInt:
		y := rhs.Int64()
		return x == y, true
	}
	return false, false
}

// numericCompare ranks two numbers, reporting false when either operand is
// not a number. A pair with a NaN has no order and ranks as unordered.
func numericCompare(a, b Object) (int, bool) {
	switch lhs := a.(type) {
	case *smallInt:
		x := lhs.Int64()
		switch rhs := b.(type) {
		case *smallInt:
			y := rhs.Int64()
			return compareOrdered(x, y), true
		case Float:
			x := Float(x)
			return compareFloats(x, rhs), true
		case *bigInt:
			y := rhs.Int64()
			return compareOrdered(x, y), true
		}
	case Float:
		switch rhs := b.(type) {
		case Float:
			return compareFloats(lhs, rhs), true
		case *smallInt:
			y := Float(rhs.Int64())
			return compareFloats(lhs, y), true
		case *bigInt:
			y := Float(rhs.Int64())
			return compareFloats(lhs, y), true
		}
	case *bigInt:
		return intCompare(lhs.Int64(), b)
	}
	return 0, false
}

func intCompare(x int64, b Object) (int, bool) {
	switch rhs := b.(type) {
	case *smallInt:
		y := rhs.Int64()
		return compareOrdered(x, y), true
	case Float:
		x := Float(x)
		return compareFloats(x, rhs), true
	case *bigInt:
		y := rhs.Int64()
		return compareOrdered(x, y), true
	}
	return 0, false
}

// unordered is the rank of a pair of numbers with a NaN among them. It is
// outside -1, 0 and 1, so `c < 0`, `c <= 0` and `c == 1` are all false for
// it, which is how the ordering operators answer false for NaN (IEEE 754)
// without a test of their own; Compare reports it as errUnordered.
const unordered = 2

// compareOrdered ranks two values of the same totally ordered type.
func compareOrdered[T int64 | String](a, b T) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// compareFloats ranks two floats, unordered when either is NaN.
func compareFloats(a, b Float) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	case a == b:
		return 0
	}
	return unordered
}

// errUnordered is what ordering a NaN raises anywhere but in the four
// ordering operators: compare(), sorting, max and min have no answer to give.
func errUnordered() error { return NewValueError("cannot order NaN") }

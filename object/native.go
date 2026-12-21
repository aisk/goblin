package object

// Operators with a native integer on the right.
//
// The transpiler keeps provably-integer locals as Go int64; when such a value
// meets a boxed operand (a list element, a parameter, a field) the general
// entry points would first box it and then dispatch on the type of both
// sides. Boxing a small Int no longer allocates, but the second dispatch is
// still most of the cost (nqueens runs about 60% slower without these). These
// variants take the integer as it is and answer the numeric cases directly. Every other receiver reaches exactly
// the boxed call it would have reached anyway, so a user type's Num or
// Ord impl sees the same Int operand and produces the same error text.
//
// Only the boxed-left, native-right shape has a variant: the operators are
// not symmetric (`a - b`, and which side's error is reported when neither
// side handles the pair), and that shape — an accumulator or element on the
// left, a counter or constant on the right — is the one hot code is made of.

func AddInt(a Object, b int64) (Object, error) {
	switch lhs := a.(type) {
	case *smallInt:
		if c, ok := CheckedAdd(lhs.Int64(), b); ok {
			return NewInt(c), nil
		}
		return nil, NewIntegerOverflow()
	case Float:
		return lhs + Float(b), nil
	case *bigInt:
		if c, ok := CheckedAdd(lhs.Int64(), b); ok {
			return NewInt(c), nil
		}
		return nil, NewIntegerOverflow()
	}
	return Add(a, NewInt(b))
}

func MinusInt(a Object, b int64) (Object, error) {
	switch lhs := a.(type) {
	case *smallInt:
		if c, ok := CheckedSub(lhs.Int64(), b); ok {
			return NewInt(c), nil
		}
		return nil, NewIntegerOverflow()
	case Float:
		return lhs - Float(b), nil
	case *bigInt:
		if c, ok := CheckedSub(lhs.Int64(), b); ok {
			return NewInt(c), nil
		}
		return nil, NewIntegerOverflow()
	}
	return Minus(a, NewInt(b))
}

func MultiplyInt(a Object, b int64) (Object, error) {
	switch lhs := a.(type) {
	case *smallInt:
		if c, ok := CheckedMul(lhs.Int64(), b); ok {
			return NewInt(c), nil
		}
		return nil, NewIntegerOverflow()
	case Float:
		return lhs * Float(b), nil
	case *bigInt:
		if c, ok := CheckedMul(lhs.Int64(), b); ok {
			return NewInt(c), nil
		}
		return nil, NewIntegerOverflow()
	}
	return Multiply(a, NewInt(b))
}

// DivideInt and ModuloInt keep the zero check on the general path: it is
// exactly the error the boxed call raises.
func DivideInt(a Object, b int64) (Object, error) {
	if b != 0 {
		switch lhs := a.(type) {
		case *smallInt:
			if c, ok := CheckedDiv(lhs.Int64(), b); ok {
				return NewInt(c), nil
			}
			return nil, NewIntegerOverflow()
		case Float:
			return lhs / Float(b), nil
		case *bigInt:
			if c, ok := CheckedDiv(lhs.Int64(), b); ok {
				return NewInt(c), nil
			}
			return nil, NewIntegerOverflow()
		}
	}
	return Divide(a, NewInt(b))
}

func ModuloInt(a Object, b int64) (Object, error) {
	if b != 0 {
		if x, ok := AsInt(a); ok {
			return NewInt(x % b), nil
		}
	}
	return Modulo(a, NewInt(b))
}

// LessInt, LessEqualInt, GreaterInt and GreaterEqualInt are the ordering
// operators with a native integer on the right.
func LessInt(a Object, b int64) (bool, error) {
	if x, ok := AsInt(a); ok {
		return x < b, nil
	}
	return Less(a, NewInt(b))
}

func LessEqualInt(a Object, b int64) (bool, error) {
	if x, ok := AsInt(a); ok {
		return x <= b, nil
	}
	return LessEqual(a, NewInt(b))
}

func GreaterInt(a Object, b int64) (bool, error) {
	if x, ok := AsInt(a); ok {
		return x > b, nil
	}
	return Greater(a, NewInt(b))
}

func GreaterEqualInt(a Object, b int64) (bool, error) {
	if x, ok := AsInt(a); ok {
		return x >= b, nil
	}
	return GreaterEqual(a, NewInt(b))
}

// EqualsInt is symmetric like Equals, so the transpiler may use it for the
// native-left shape as well.
func EqualsInt(a Object, b int64) (bool, error) {
	if x, ok := AsInt(a); ok {
		return x == b, nil
	}
	return Equals(a, NewInt(b))
}

func NotEqualsInt(a Object, b int64) (bool, error) {
	if x, ok := AsInt(a); ok {
		return x != b, nil
	}
	return NotEquals(a, NewInt(b))
}

package object

// Add, Minus, Multiply, Divide and Modulo are the entry points both backends
// use for the arithmetic operators. They run the left operand's own method
// first and fall back to the right operand's reflected method (RAdd and
// friends, the Go side of Add.radd) when the left one reports that it does not
// know the type —
// the same rule Compare and Equals follow, so only a TypeError triggers the
// fallback and every other failure propagates. Unlike comparison, arithmetic
// cannot simply swap its operands — `a - b` is not `b - a` — which is why the
// right operand needs a handler of its own rather than a flipped result.
//
// Numeric operands, which every arithmetic-heavy loop is made of, are answered
// straight from the shared numeric helpers: no reflected dispatch can apply to
// them, so the general path's interface call would be pure overhead.
func Add(a, b Object) (Object, error) {
	if result, ok, err := numericAdd(a, b); ok {
		return result, err
	}
	res, err := a.Add(b)
	if err == nil {
		return res, nil
	}
	if !notHandled(err) {
		return nil, err
	}
	if res, handled, rerr := b.RAdd(a); handled {
		return res, rerr
	}
	return nil, err
}

func Minus(a, b Object) (Object, error) {
	if result, ok, err := numericMinus(a, b); ok {
		return result, err
	}
	res, err := a.Minus(b)
	if err == nil {
		return res, nil
	}
	if !notHandled(err) {
		return nil, err
	}
	if res, handled, rerr := b.RMinus(a); handled {
		return res, rerr
	}
	return nil, err
}

func Multiply(a, b Object) (Object, error) {
	if result, ok, err := numericMultiply(a, b); ok {
		return result, err
	}
	res, err := a.Multiply(b)
	if err == nil {
		return res, nil
	}
	if !notHandled(err) {
		return nil, err
	}
	if res, handled, rerr := b.RMultiply(a); handled {
		return res, rerr
	}
	return nil, err
}

func Divide(a, b Object) (Object, error) {
	if result, ok, err := numericDivide(a, b); ok {
		return result, err
	}
	res, err := a.Divide(b)
	if err == nil {
		return res, nil
	}
	if !notHandled(err) {
		return nil, err
	}
	if res, handled, rerr := b.RDivide(a); handled {
		return res, rerr
	}
	return nil, err
}

func Modulo(a, b Object) (Object, error) {
	if result, ok, err := numericModulo(a, b); ok {
		return result, err
	}
	res, err := a.Modulo(b)
	if err == nil {
		return res, nil
	}
	if !notHandled(err) {
		return nil, err
	}
	if res, handled, rerr := b.RModulo(a); handled {
		return res, rerr
	}
	return nil, err
}

// Not is the entry point both backends use for the ! operator: the negation of
// the operand's truth value, with no separate overload.
func Not(v Object) (Object, error) {
	b, err := v.ToBool()
	if err != nil {
		return nil, err
	}
	return Bool(!b), nil
}

// Positive and Negate are the entry points both backends use for the unary
// + and - operators. + is for numbers only and returns the operand unchanged;
// - flips a number's sign and negates a user value through Neg.neg. Anything
// else is a TypeError.
func Positive(v Object) (Object, error) {
	switch v.(type) {
	case *smallInt, *bigInt, Float:
		return v, nil
	}
	return nil, NewTypeError("cannot apply unary + to %s", v.TypeName())
}

func Negate(v Object) (Object, error) {
	if x, ok := AsInt(v); ok {
		neg, ok := CheckedNeg(x)
		if !ok {
			return nil, NewIntegerOverflow()
		}
		return NewInt(neg), nil
	}
	switch n := v.(type) {
	case Float:
		return Float(-float64(n)), nil
	case UserValue:
		if impl := n.UserType().impls[negID]; impl != nil {
			return impl.call(n, NegNeg, []Object{n})
		}
		return nil, NewUnsupportedError(v.TypeName(), ErrFmtCannotNegate+missingImplHint, v.TypeName(), "Neg", v.TypeName())
	}
	return nil, Unsupported(v.TypeName(), ErrFmtCannotNegate)
}

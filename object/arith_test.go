package object

import (
	"errors"
	"testing"
)

// rightObj stands in for a user type whose Add, Div and Mod impls define radd,
// rdiv and rmod: it completes those operations from the right, stays silent about subtraction,
// and raises from multiplication the way a failing reflected method does.
type rightObj struct{ Unit }

func (r *rightObj) TypeName() string { return "rightObj" }

func (r *rightObj) RAdd(left Object) (Object, bool, error) {
	return String("radd " + inspect(left)), true, nil
}

func (r *rightObj) RDivide(left Object) (Object, bool, error) {
	return String("rdiv " + inspect(left)), true, nil
}

func (r *rightObj) RModulo(left Object) (Object, bool, error) {
	return String("rmod " + inspect(left)), true, nil
}

func (r *rightObj) RMultiply(Object) (Object, bool, error) {
	return nil, true, NewValueError("bad multiplier")
}

// pickyObj accepts only integers on its right-hand side, the way a built-in
// that reads in either operand order does.
type pickyObj struct{ Unit }

func (p *pickyObj) TypeName() string { return "pickyObj" }

func (p *pickyObj) RAdd(left Object) (Object, bool, error) {
	if _, ok := left.(Integer); !ok {
		return nil, false, nil
	}
	return String("picky"), true, nil
}

func TestArithNumeric(t *testing.T) {
	cases := []struct {
		name string
		got  func() (Object, error)
		want Object
	}{
		{"int + int", func() (Object, error) { return Add(NewInt(1), NewInt(2)) }, NewInt(3)},
		{"int + float", func() (Object, error) { return Add(NewInt(1), Float(0.5)) }, Float(1.5)},
		{"float - int", func() (Object, error) { return Minus(Float(1.5), NewInt(1)) }, Float(0.5)},
		{"int * float", func() (Object, error) { return Multiply(NewInt(3), Float(0.5)) }, Float(1.5)},
		{"int / int truncates", func() (Object, error) { return Divide(NewInt(7), NewInt(2)) }, NewInt(3)},
		{"int / float", func() (Object, error) { return Divide(NewInt(7), Float(2)) }, Float(3.5)},
		{"int % int", func() (Object, error) { return Modulo(NewInt(7), NewInt(3)) }, NewInt(1)},
		{"negative int % int", func() (Object, error) { return Modulo(NewInt(-7), NewInt(3)) }, NewInt(-1)},
		{"int % float", func() (Object, error) { return Modulo(NewInt(7), Float(2.5)) }, Float(2)},
		{"float % int", func() (Object, error) { return Modulo(Float(7.5), NewInt(2)) }, Float(1.5)},
		{"string + string", func() (Object, error) { return Add(String("a"), String("b")) }, String("ab")},
	}
	for _, tc := range cases {
		got, err := tc.got()
		if err != nil {
			t.Errorf("%s: unexpected error: %v", tc.name, err)
			continue
		}
		if eq, err := Equals(got, tc.want); err != nil || !eq {
			t.Errorf("%s = %s, want %s", tc.name, inspect(got), inspect(tc.want))
		}
	}
}

func TestArithDivideByZero(t *testing.T) {
	for _, divisor := range []Object{NewInt(0), Float(0)} {
		for _, dividend := range []Object{NewInt(1), Float(1)} {
			_, err := Divide(dividend, divisor)
			if !errors.Is(err, ZeroDivisionError) {
				t.Errorf("%s / %s: error = %v, want ZeroDivisionError", inspect(dividend), inspect(divisor), err)
			}
		}
	}
}

func TestArithModuloByZero(t *testing.T) {
	for _, divisor := range []Object{NewInt(0), Float(0)} {
		for _, dividend := range []Object{NewInt(1), Float(1)} {
			_, err := Modulo(dividend, divisor)
			if !errors.Is(err, ZeroDivisionError) {
				t.Errorf("%s %% %s: error = %v, want ZeroDivisionError", inspect(dividend), inspect(divisor), err)
			}
		}
	}
}

func TestArithReflected(t *testing.T) {
	right := &rightObj{}

	if got, err := Add(NewInt(1), right); err != nil || inspect(got) != "radd 1" {
		t.Errorf("Add = %v, %v; want \"radd 1\"", got, err)
	}
	if got, err := Divide(NewInt(8), right); err != nil || inspect(got) != "rdiv 8" {
		t.Errorf("Divide = %v, %v; want \"rdiv 8\"", got, err)
	}
	if got, err := Modulo(NewInt(8), right); err != nil || inspect(got) != "rmod 8" {
		t.Errorf("Modulo = %v, %v; want \"rmod 8\"", got, err)
	}

	// No RMinus at all: the left operand's error stands.
	_, err := Minus(NewInt(1), right)
	if want := "cannot subtract Int and rightObj"; err == nil || err.Error() != want {
		t.Errorf("Minus error = %v, want %q", err, want)
	}

	// A reflected method that fails reports its own error, not the left
	// operand's type error.
	_, err = Multiply(NewInt(1), right)
	if !errors.Is(err, ValueError) {
		t.Errorf("Multiply error = %v, want ValueError", err)
	}
}

func TestArithReflectedDeclined(t *testing.T) {
	// The handler exists but does not accept this left operand, so the pair is
	// reported by the left operand, which is the one the expression named first.
	_, err := Add(String("x"), &pickyObj{})
	if want := "cannot add String and pickyObj"; err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
	if got, err := Add(NewInt(1), &pickyObj{}); err != nil || inspect(got) != "picky" {
		t.Fatalf("Add = %v, %v; want \"picky\"", got, err)
	}
}

func TestArithKeepsNonTypeErrors(t *testing.T) {
	// Division by zero is not a "these operands do not fit" signal, so it is
	// never replaced by a reflected attempt.
	if _, err := Divide(NewInt(1), NewInt(0)); !errors.Is(err, ZeroDivisionError) {
		t.Fatalf("error = %v, want ZeroDivisionError", err)
	}
}

func TestArithBuiltinRepetition(t *testing.T) {
	got, err := Multiply(NewInt(3), String("ab"))
	if err != nil || inspect(got) != "ababab" {
		t.Fatalf("3 * \"ab\" = %v, %v; want \"ababab\"", got, err)
	}
	list := &List{Elements: []Object{NewInt(1), NewInt(2)}}
	got, err = Multiply(NewInt(2), list)
	eq, eqErr := Equals(got, &List{Elements: []Object{NewInt(1), NewInt(2), NewInt(1), NewInt(2)}})
	if err != nil || eqErr != nil || !eq {
		t.Fatalf("2 * [1, 2] = %v, %v", got, err)
	}
	// A non-integer left operand is still an error, reported by that operand.
	if _, err := Multiply(String("x"), String("y")); err == nil {
		t.Fatal("expected an error multiplying two strings")
	}
}

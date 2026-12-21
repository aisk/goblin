package object

import (
	"fmt"
	"math"
	"strconv"
	"time"
)

// ArgParser is a fluent helper for extracting and type-checking the arguments
// of a builtin function. It removes the boilerplate of manually asserting types
// and constructing TypeErrors for every parameter.
//
// The order in which the typed accessors (Int, Str, ...) are called defines the
// positional order of the parameters, so there is no need to declare a separate
// parameter-name slice. Keyword arguments take precedence over positional ones.
//
// Errors are accumulated: once any accessor fails, subsequent accessors become
// no-ops returning zero values, and the first error is reported by Finish. This
// lets callers grab every argument up front and check for errors exactly once:
//
//	p := NewArgParser("range", args)
//	start, end := p.Int("start"), p.Int("end")
//	if err := p.Finish(); err != nil {
//		return nil, err
//	}
//
// ArgParser holds nothing that points back into the call arguments. Go's
// escape analysis does not distinguish a struct's fields: anything the parser
// hands out, an *Error included, would make the caller's argument slice escape
// with it. So the pending failure is kept as the message *suffix* (a fresh
// string, not derived from the arguments) and Finish builds the Error from it,
// which is what lets a call site's object.Args literal stay on the stack.
type ArgParser struct {
	funcName string
	call     CallArgs
	pos      int
	// used marks consumed keyword arguments by their index in call.Keyword.
	// A call with more than 64 keyword arguments spills into usedHigh, which
	// no real call reaches.
	used     uint64
	usedHigh []bool
	failed   bool
	errMsg   string
	// valueErr makes the pending failure a ValueError rather than the
	// TypeError every other failure is.
	valueErr bool
	// dataErr is the error reading a stream passed as data (DataBytes),
	// which Finish returns as it is.
	dataErr error
}

// NewArgParser creates an ArgParser for the given function name and call arguments.
func NewArgParser(funcName string, call CallArgs) *ArgParser {
	return &ArgParser{funcName: funcName, call: call}
}

// fail records the first failure, as the part of the message that follows the
// function name.
func (p *ArgParser) fail(msg string) {
	if !p.failed {
		p.failed = true
		p.errMsg = msg
	}
}

func (p *ArgParser) isUsed(i int) bool {
	if i < 64 {
		return p.used&(1<<uint(i)) != 0
	}
	return i-64 < len(p.usedHigh) && p.usedHigh[i-64]
}

func (p *ArgParser) markUsed(i int) {
	if i < 64 {
		p.used |= 1 << uint(i)
		return
	}
	if p.usedHigh == nil {
		p.usedHigh = make([]bool, len(p.call.Keyword)-64)
	}
	p.usedHigh[i-64] = true
}

// RequireNoArgs rejects any positional or keyword argument. It is the
// canonical check for nullary builtins and methods.
func RequireNoArgs(funcName string, call CallArgs) error {
	return NewArgParser(funcName, call).Finish()
}

// next returns the raw value bound to name, consuming a positional slot when the
// value is not supplied by keyword. The second result is false when no value is
// available (a required argument is missing) or when the parser is already in an
// error state.
func (p *ArgParser) next(name string) (Object, bool) {
	if p.failed {
		return nil, false
	}
	for i := range p.call.Keyword {
		if p.call.Keyword[i].Name != name {
			continue
		}
		// An unconsumed positional slot would have bound to this parameter,
		// so the caller supplied it both positionally and by keyword.
		if p.isUsed(i) || p.pos < len(p.call.Positional) {
			p.fail("() got multiple values for argument '" + name + "'")
			return nil, false
		}
		p.markUsed(i)
		return p.call.Keyword[i].Value, true
	}
	if p.pos < len(p.call.Positional) {
		v := p.call.Positional[p.pos]
		p.pos++
		return v, true
	}
	return nil, false
}

// required fetches the raw value for name, recording a missing-argument error
// when absent.
func (p *ArgParser) required(name string) (Object, bool) {
	v, ok := p.next(name)
	if !ok {
		p.fail("() missing required argument: '" + name + "'")
	}
	return v, ok
}

// typeErr records a type mismatch error for the given argument, unless one is
// already pending.
func (p *ArgParser) typeErr(name, want string, got Object) {
	p.fail("() argument '" + name + "' must be " + want + ", got " + got.TypeName())
}

// Any returns the raw Object bound to a required argument.
func (p *ArgParser) Any(name string) Object {
	v, ok := p.required(name)
	if !ok {
		return nil
	}
	return v
}

// AnyOr returns the raw Object bound to an optional argument, or def when absent.
func (p *ArgParser) AnyOr(name string, def Object) Object {
	v, ok := p.next(name)
	if !ok {
		return def
	}
	return v
}

// OptionalAny returns an optional Object and whether it was explicitly
// supplied. It preserves the distinction between omission and passing nil.
func (p *ArgParser) OptionalAny(name string) (Object, bool) {
	return p.next(name)
}

// argValue extracts a required argument, asserting it has the concrete type T
// and recording a type error (naming the expected type want) on mismatch. It
// backs the typed accessor methods below; it is a package-level function only
// because Go methods cannot take their own type parameters.
func argValue[T Object](p *ArgParser, name, want string) T {
	var zero T
	v, ok := p.required(name)
	if !ok {
		return zero
	}
	t, ok := v.(T)
	if !ok {
		p.typeErr(name, want, v)
		return zero
	}
	return t
}

// argValueOr extracts an optional argument of concrete type T, returning def
// when the argument is absent.
func argValueOr[T Object](p *ArgParser, name, want string, def T) T {
	v, ok := p.next(name)
	if !ok {
		return def
	}
	t, ok := v.(T)
	if !ok {
		p.typeErr(name, want, v)
		return def
	}
	return t
}

// optionalArgValue extracts an optional argument of concrete type T and
// reports whether it was supplied.
func optionalArgValue[T Object](p *ArgParser, name, want string) (T, bool) {
	var zero T
	v, ok := p.next(name)
	if !ok {
		return zero, false
	}
	t, ok := v.(T)
	if !ok {
		p.typeErr(name, want, v)
		return zero, true
	}
	return t, true
}

// Int returns a required Int argument.
func (p *ArgParser) Int(name string) int64 {
	v, ok := p.required(name)
	if !ok {
		return 0
	}
	return p.intValue(name, v, "Int", 0)
}

// intValue unboxes v, recording a type error naming want when it is no Int.
func (p *ArgParser) intValue(name string, v Object, want string, def int64) int64 {
	n, ok := AsInt(v)
	if !ok {
		p.typeErr(name, want, v)
		return def
	}
	return n
}

// IntOr returns an optional Int argument, or def when absent.
func (p *ArgParser) IntOr(name string, def int64) int64 {
	v, ok := p.next(name)
	if !ok {
		return def
	}
	return p.intValue(name, v, "Int", def)
}

// StartEnd reads the (start, end) pair of range() and every function shaped
// like it (rand.int): start defaults to 0, and a single positional argument
// with no keywords is end, not start.
func (p *ArgParser) StartEnd() (start, end int64) {
	if len(p.call.Positional)-p.pos == 1 && len(p.call.Keyword) == 0 {
		return 0, p.Int("end")
	}
	return p.IntOr("start", 0), p.Int("end")
}

// OptionalInt returns an optional Int and whether it was supplied.
func (p *ArgParser) OptionalInt(name string) (int64, bool) {
	v, ok := p.next(name)
	if !ok {
		return 0, false
	}
	return p.intValue(name, v, "Int", 0), true
}

// Float returns a required Float argument.
func (p *ArgParser) Float(name string) Float { return argValue[Float](p, name, "Float") }

// FloatOr returns an optional Float argument, or def when absent.
func (p *ArgParser) FloatOr(name string, def Float) Float {
	return argValueOr(p, name, "Float", def)
}

// Str returns a required String argument.
func (p *ArgParser) Str(name string) String { return argValue[String](p, name, "String") }

// StrOr returns an optional String argument, or def when absent.
func (p *ArgParser) StrOr(name string, def String) String {
	return argValueOr(p, name, "String", def)
}

// Bool returns a required Bool argument.
func (p *ArgParser) Bool(name string) Bool { return argValue[Bool](p, name, "Bool") }

// BoolOr returns an optional Bool argument, or def when absent.
func (p *ArgParser) BoolOr(name string, def Bool) Bool {
	return argValueOr(p, name, "Bool", def)
}

// Bytes returns a required Bytes argument.
func (p *ArgParser) Bytes(name string) Bytes { return argValue[Bytes](p, name, "Bytes") }

// BytesOr returns an optional Bytes argument, or def when absent.
func (p *ArgParser) BytesOr(name string, def Bytes) Bytes {
	return argValueOr(p, name, "Bytes", def)
}

// BytesLike returns a required argument that may be either Bytes or str,
// coerced to []byte. It backs the ubiquitous "data" parameter of the encoding,
// hashing and compression builtins.
func (p *ArgParser) BytesLike(name string) []byte {
	v, ok := p.required(name)
	if !ok {
		return nil
	}
	switch b := v.(type) {
	case Bytes:
		return []byte(b)
	case String:
		return []byte(b)
	default:
		p.typeErr(name, "Bytes or String", v)
		return nil
	}
}

// List returns a required list argument.
func (p *ArgParser) List(name string) *List { return argValue[*List](p, name, "List") }

// ListOr returns an optional list argument, or def when absent.
func (p *ArgParser) ListOr(name string, def *List) *List {
	return argValueOr(p, name, "List", def)
}

// Dict returns a required dict argument.
func (p *ArgParser) Dict(name string) *Dict { return argValue[*Dict](p, name, "Dict") }

// DictOr returns an optional dict argument, or def when absent.
func (p *ArgParser) DictOr(name string, def *Dict) *Dict {
	return argValueOr(p, name, "Dict", def)
}

// Func returns a required callable argument (see AsFunction). A value that is
// not callable is reported as "must be callable".
func (p *ArgParser) Func(name string) *Function {
	v, ok := p.required(name)
	if !ok {
		return nil
	}
	fn, ok := AsFunction(v)
	if !ok {
		p.typeErr(name, "callable", v)
	}
	return fn
}

// nullableArgValue extracts an optional argument of concrete type T where nil
// means the same as leaving it out. ok is false then; any other type is
// reported as a TypeError naming T or Nil.
func nullableArgValue[T Object](p *ArgParser, name, want string) (T, bool) {
	var zero T
	v, ok := p.next(name)
	if !ok || v == Nil {
		return zero, false
	}
	t, ok := v.(T)
	if !ok {
		p.typeErr(name, want+" or Nil", v)
		return zero, false
	}
	return t, true
}

// NullableInt returns an optional Int argument and whether there is one:
// leaving it out and passing nil both report false.
func (p *ArgParser) NullableInt(name string) (int64, bool) {
	v, ok := p.next(name)
	if !ok || v == Nil {
		return 0, false
	}
	n, ok := AsInt(v)
	if !ok {
		p.typeErr(name, "Int or Nil", v)
	}
	return n, ok
}

// NullableStr returns an optional String argument; see NullableInt.
func (p *ArgParser) NullableStr(name string) (String, bool) {
	return nullableArgValue[String](p, name, "String")
}

// NullableList returns an optional List argument; see NullableInt.
func (p *ArgParser) NullableList(name string) (*List, bool) {
	return nullableArgValue[*List](p, name, "List")
}

// NullableFunc returns an optional callable argument; see NullableInt and
// Func.
func (p *ArgParser) NullableFunc(name string) (*Function, bool) {
	v, ok := p.next(name)
	if !ok || v == Nil {
		return nil, false
	}
	fn, ok := AsFunction(v)
	if !ok {
		p.typeErr(name, "callable or Nil", v)
	}
	return fn, ok
}

// Number returns a required argument that must be an Integer or Float, as the
// original Object so callers that need to distinguish the two kinds can
// type-switch on it. It backs the typical "numeric" parameter of mathematical
// builtins; once the parser has accepted the value no further type check is
// needed.
func (p *ArgParser) Number(name string) Object {
	v, ok := p.required(name)
	if !ok {
		return nil
	}
	switch v.(type) {
	case Integer, Float:
		return v
	default:
		p.typeErr(name, "Int or Float", v)
		return nil
	}
}

// NumberOr returns an optional Integer or Float argument, or def when absent.
func (p *ArgParser) NumberOr(name string, def Object) Object {
	v, ok := p.next(name)
	if !ok {
		return def
	}
	switch v.(type) {
	case Integer, Float:
		return v
	default:
		p.typeErr(name, "Int or Float", v)
		return def
	}
}

// Float64 returns a required numeric (Integer or Float) argument as a float64.
// It is a convenience for mathematical builtins that do not need to distinguish
// the two kinds; callers that must (e.g. to preserve int-ness) should use
// Number instead.
func (p *ArgParser) Float64(name string) float64 {
	v := p.Number(name)
	switch n := v.(type) {
	case Integer:
		return float64(n.Int64())
	case Float:
		return float64(n)
	}
	return 0
}

// Timeout returns an optional `timeout=` argument, a number of seconds, as a
// duration, and whether there is one: nil is the same as leaving it out and
// means no time limit. Every blocking operation takes its time limit through
// this accessor, so they all accept and reject the same values: an Integer
// or Float, a negative one raising ValueError and any other type TypeError.
func (p *ArgParser) Timeout(name string) (time.Duration, bool) {
	d, limited, _ := p.OptionalTimeout(name)
	return d, limited
}

// OptionalTimeout is Timeout for a parameter whose default is not "no
// limit": given reports whether the caller passed the argument at all, so
// that leaving it out can mean the default while nil means no limit.
func (p *ArgParser) OptionalTimeout(name string) (d time.Duration, limited bool, given bool) {
	v, ok := p.next(name)
	if !ok {
		return 0, false, false
	}
	d, limited = p.timeoutValue(name, v)
	return d, limited, true
}

func (p *ArgParser) timeoutValue(name string, v Object) (time.Duration, bool) {
	if v == Nil {
		return 0, false
	}
	var seconds float64
	switch n := v.(type) {
	case Integer:
		seconds = float64(n.Int64())
	case Float:
		seconds = float64(n)
	default:
		p.typeErr(name, "Int, Float or Nil", v)
		return 0, false
	}
	if seconds < 0 || math.IsNaN(seconds) {
		if !p.failed {
			p.fail("() " + negativeText(name, strconv.FormatFloat(seconds, 'g', -1, 64)))
			p.valueErr = true
		}
		return 0, false
	}
	if seconds >= float64(math.MaxInt64)/float64(time.Second) {
		return time.Duration(math.MaxInt64), true
	}
	return time.Duration(seconds * float64(time.Second)), true
}

// Rest consumes and returns all remaining positional arguments. It should be
// called after the fixed positional accessors and captures the variadic tail.
func (p *ArgParser) Rest() Args {
	if p.failed {
		return nil
	}
	rest := p.call.Positional[p.pos:]
	p.pos = len(p.call.Positional)
	return rest
}

// KeywordRest consumes and returns every keyword argument no accessor has
// taken, in the order they were supplied. It captures an open-ended set of
// named values (the data of `Error(message, **data)`) and should be called
// after the named accessors.
func (p *ArgParser) KeywordRest() Kwargs {
	if p.failed {
		return nil
	}
	var rest Kwargs
	for i := range p.call.Keyword {
		if !p.isUsed(i) {
			p.markUsed(i)
			rest = append(rest, p.call.Keyword[i])
		}
	}
	return rest
}

// Finish reports the first error encountered, or an error describing any
// unconsumed positional arguments or unexpected keyword arguments. Callers that
// accept an open-ended argument list should call Rest before Finish.
func (p *ArgParser) Finish() error {
	// A keyword supplied twice (through `**`) is the call's first mistake,
	// whatever the accessors made of it. Checked here rather than in
	// NewArgParser, which must stay small enough to inline.
	if len(p.call.Keyword) > 1 {
		if name, dup := p.call.Keyword.Duplicate(); dup {
			return NewTypeErrorText(p.funcName + "() got multiple values for argument '" + name + "'")
		}
	}
	if p.failed {
		if p.dataErr != nil {
			return p.dataErr
		}
		if p.valueErr {
			return &Error{Value: p.funcName + p.errMsg, Wrapped: ValueError}
		}
		return NewTypeErrorText(p.funcName + p.errMsg)
	}
	if p.pos < len(p.call.Positional) {
		return NewTypeErrorText(p.funcName + "() takes " + strconv.Itoa(p.pos) +
			" positional arguments, got " + strconv.Itoa(len(p.call.Positional)))
	}
	for i := range p.call.Keyword {
		if !p.isUsed(i) {
			return NewTypeErrorText(p.funcName + "() got an unexpected keyword argument '" + p.call.Keyword[i].Name + "'")
		}
	}
	return nil
}

// NegativeArgumentError is the ValueError for a count, size, limit or
// number of seconds below zero, so every function words it the same way:
// `read() argument 'size' must be non-negative, got -1`. got is the value as
// the message shows it.
func NegativeArgumentError(funcName, name string, got any) *Error {
	return NewValueError("%s() %s", funcName, negativeText(name, fmt.Sprint(got)))
}

// RangeArgumentError is the ValueError for an argument outside an
// inclusive range: `exit() argument 'code' must be between 0 and 255, got
// 256`. The bounds and got are shown as given, so a mode can be written in
// octal.
func RangeArgumentError(funcName, name string, low, high, got any) *Error {
	return NewValueError("%s() argument '%s' must be between %v and %v, got %v", funcName, name, low, high, got)
}

func negativeText(name, got string) string {
	return "argument '" + name + "' must be non-negative, got " + got
}

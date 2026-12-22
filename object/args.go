package object

type Args []Object

// KwArg is one keyword argument, paired with the name it was supplied under.
type KwArg struct {
	Name  string
	Value Object
}

// Kwargs holds a call's keyword arguments in the order they were supplied. A
// call carries a handful of keywords at most, so a linear scan beats the map
// this used to be: the map had to be allocated on every call that passed even
// one keyword argument, which the argument-parsing path then paid for again.
type Kwargs []KwArg

// Get returns the value supplied under name, reporting whether it was present.
func (k Kwargs) Get(name string) (Object, bool) {
	for i := range k {
		if k[i].Name == name {
			return k[i].Value, true
		}
	}
	return nil, false
}

// Duplicate returns the first name supplied twice, which the callee reports
// as `f() got multiple values for argument 'name'`. Building the arguments
// cannot report it: the callee's name is not known there.
func (k Kwargs) Duplicate() (string, bool) {
	for i := 1; i < len(k); i++ {
		for j := 0; j < i; j++ {
			if k[i].Name == k[j].Name {
				return k[i].Name, true
			}
		}
	}
	return "", false
}

// Set binds name to value, replacing an existing binding of that name.
func (k *Kwargs) Set(name string, value Object) {
	for i := range *k {
		if (*k)[i].Name == name {
			(*k)[i].Value = value
			return
		}
	}
	*k = append(*k, KwArg{Name: name, Value: value})
}

// CallArgs carries the arguments of one call. Both slices belong to the
// caller and are valid only for the duration of the call: a callee that needs
// them afterwards (to run later, or on another goroutine) must copy what it
// keeps. The runtime relies on this to reuse one argument slice across the
// many calls a callback-taking method such as List.map makes.
type CallArgs struct {
	Positional Args
	Keyword    Kwargs
}

// AddKeyword records one keyword argument. Both backends build keyword
// arguments through this. A name supplied twice (through `**`; the checker
// rejects two literal keywords of one name) is kept, and the callee rejects
// it with its own name in the message: BindArguments, ArgParser.Finish and the
// Dict constructor check Kwargs.Duplicate.
func (c *CallArgs) AddKeyword(name string, value Object) error {
	c.Keyword = append(c.Keyword, KwArg{Name: name, Value: value})
	return nil
}

// UnpackKeywords merges a **-unpacked value into the keyword arguments. The
// value must be a dict with string keys; a name that was already supplied is
// left for the callee to reject, as for AddKeyword.
func (c *CallArgs) UnpackKeywords(v Object) error {
	d, ok := v.(*Dict)
	if !ok {
		return NewTypeError("argument after ** must be Dict, got %s", v.TypeName())
	}
	for _, entry := range d.Entries() {
		key, ok := entry.Key.(String)
		if !ok {
			return NewTypeError("keyword argument name must be String, got %s", entry.Key.TypeName())
		}
		if err := c.AddKeyword(string(key), entry.Value); err != nil {
			return err
		}
	}
	return nil
}

// copy returns the same arguments backed by fresh storage. Passing arguments
// into a callee escape analysis cannot see through (an interface method, a
// function value) marks them as escaping, which would force every call site's
// literal onto the heap. Copying at the boundary keeps that cost on the paths
// that actually take it.
func (c CallArgs) copy() CallArgs {
	var out CallArgs
	if len(c.Positional) > 0 {
		out.Positional = append(Args(nil), c.Positional...)
	}
	if len(c.Keyword) > 0 {
		out.Keyword = append(Kwargs(nil), c.Keyword...)
	}
	return out
}

// ParamDefault computes a parameter's default value. Binding calls it only
// when the argument is absent, so defaults are evaluated per call and a failing
// default expression fails the call itself.
type ParamDefault func() (Object, error)

// BindArguments binds positional and keyword arguments to parameters, returning
// one value per parameter in declaration order, followed by the *varargs list
// and the **kwargs dict when those capture parameters are declared. defaults is
// either nil or parallel to params, with a nil entry per required parameter.
func BindArguments(funcName string, params []string, defaults []ParamDefault, varArgsParam, kwArgsParam string, call CallArgs) ([]Object, error) {
	if varArgsParam == "" && len(call.Positional) > len(params) {
		return nil, NewTypeError("%s() takes %d positional arguments, got %d", funcName, len(params), len(call.Positional))
	}
	extra := 0
	if varArgsParam != "" {
		extra++
	}
	if kwArgsParam != "" {
		extra++
	}
	bound := make([]Object, len(params)+extra)
	if err := BindArgumentsInto(bound, funcName, params, defaults, varArgsParam, kwArgsParam, call); err != nil {
		return nil, err
	}
	return bound, nil
}

// BindArgumentsInto is BindArguments storing into bound, which must be all
// nil and hold one element per parameter plus one per capture parameter
// declared, for a caller that allocates it together with something else.
func BindArgumentsInto(bound []Object, funcName string, params []string, defaults []ParamDefault, varArgsParam, kwArgsParam string, call CallArgs) error {
	if varArgsParam == "" && len(call.Positional) > len(params) {
		return NewTypeError("%s() takes %d positional arguments, got %d", funcName, len(params), len(call.Positional))
	}
	extra := len(bound) - len(params)

	// Fast path for the overwhelmingly common call shape: only fixed
	// parameters, all supplied positionally.
	if extra == 0 && len(call.Keyword) == 0 && len(call.Positional) == len(params) {
		copy(bound, call.Positional)
		return nil
	}

	if len(call.Keyword) > 1 {
		if name, dup := call.Keyword.Duplicate(); dup {
			return NewTypeError("%s() got multiple values for argument '%s'", funcName, name)
		}
	}

	fixedCount := len(call.Positional)
	if fixedCount > len(params) {
		fixedCount = len(params)
	}
	copy(bound, call.Positional[:fixedCount])

	var kwExtras Kwargs
	for _, kw := range call.Keyword {
		index := -1
		for i, param := range params {
			if param == kw.Name {
				index = i
				break
			}
		}
		if index >= 0 {
			// Every slot below fixedCount already took a positional
			// argument, so a keyword naming one is a second value for it.
			if index < fixedCount {
				return NewTypeError("%s() got multiple values for argument '%s'", funcName, kw.Name)
			}
			bound[index] = kw.Value
			continue
		}
		if kwArgsParam == "" {
			return NewTypeError("%s() got an unexpected keyword argument '%s'", funcName, kw.Name)
		}
		kwExtras = append(kwExtras, kw)
	}

	for i, param := range params {
		if bound[i] != nil {
			continue
		}
		if i < len(defaults) && defaults[i] != nil {
			value, err := defaults[i]()
			if err != nil {
				return err
			}
			bound[i] = value
			continue
		}
		return NewTypeError("%s() missing required argument: '%s'", funcName, param)
	}

	next := len(params)
	if varArgsParam != "" {
		var rest []Object
		if len(call.Positional) > len(params) {
			rest = call.Positional[len(params):]
		}
		bound[next] = NewListOf(rest...)
		next++
	}

	if kwArgsParam != "" {
		d := NewDictCap(len(kwExtras))
		for _, kw := range kwExtras {
			if err := d.Set(String(kw.Name), kw.Value); err != nil {
				return err
			}
		}
		bound[next] = d
	}

	return nil
}

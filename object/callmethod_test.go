package object

import "testing"

// TestCallMethodMatchesGetAttr pins CallMethod's switch to the methodTable each
// type publishes through Attributes/GetAttr. The switch stays hand-written on
// purpose (CallMethod calls the Go method directly so escape analysis can see
// the argument list), so nothing but this test stops them from drifting apart.
func TestCallMethodMatchesGetAttr(t *testing.T) {
	// Every probe gets a fresh receiver: the methods run for real, and some
	// of them mutate.
	types := map[string]func() (Object, MethodCaller){
		"List":   func() (Object, MethodCaller) { l := &List{Elements: []Object{NewInt(1)}}; return l, l },
		"String": func() (Object, MethodCaller) { s := String("x"); return s, s },
		"Dict":   func() (Object, MethodCaller) { d := NewDict(); return d, d },
		"Bytes":  func() (Object, MethodCaller) { b := Bytes("x"); return b, b },
		"Int":    func() (Object, MethodCaller) { i := NewInt(65); return i, i.(MethodCaller) },
	}

	for typeName, fresh := range types {
		obj, _ := fresh()
		for _, name := range obj.Attributes() {
			attr, err := obj.GetAttr(name)
			if err != nil {
				t.Fatalf("%s.GetAttr(%q): %v", typeName, name, err)
			}
			_, isMethod := attr.(*Function)
			_, caller := fresh()
			_, handled, _ := caller.CallMethod(name, CallArgs{})
			// Properties (size, first, last) are plain values, and
			// "attributes" and "constructor" are not methods of the
			// receiver, so CallMethod declines them and the GetAttr
			// fallback answers instead.
			want := isMethod && name != "attributes" && name != "constructor"
			if handled != want {
				t.Errorf("%s.CallMethod(%q) handled = %v, want %v", typeName, name, handled, want)
			}
		}

		_, caller := fresh()
		if _, handled, _ := caller.CallMethod("no_such_method", CallArgs{}); handled {
			t.Errorf("%s.CallMethod handled an unknown name", typeName)
		}
	}
}

// TestCallMethodFallsBack covers the shapes CallMethod must not intercept: a
// field holding a function, and a name the receiver does not have at all.
func TestCallMethodFallsBack(t *testing.T) {
	list := &List{Elements: []Object{NewInt(1)}}
	if _, err := CallMethod(list, "no_such_method", CallArgs{}); err == nil {
		t.Fatal("expected an attribute error for an unknown method")
	}

	// A field holding a function is reached through GetAttr.
	m := &Module{Members: map[string]Object{"f": ListConstructorFn}}
	made, err := CallMethod(m, "f", CallArgs{Positional: Args{list}})
	if err != nil {
		t.Fatalf("member function via CallMethod: %v", err)
	}
	if _, ok := made.(*List); !ok {
		t.Fatalf("expected a list from the member function, got %T", made)
	}

	// size is a property, not a method: calling it falls through to GetAttr
	// and fails the same way `list.size()` does in Goblin.
	if _, err := CallMethod(list, "size", CallArgs{}); err == nil {
		t.Fatal("expected calling the size property to fail")
	}
}

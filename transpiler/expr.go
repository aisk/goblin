package transpiler

import (
	"fmt"

	"github.com/aisk/goblin/ast"
	"github.com/aisk/goblin/extension"
	"github.com/aisk/goblin/object"
	"github.com/dave/jennifer/jen"
)

func transpileObject(obj object.Object) (*jen.Statement, error) {
	switch v := obj.(type) {
	case object.Bool:
		if bool(v) {
			return jen.Qual(pathObject, "True"), nil
		}
		return jen.Qual(pathObject, "False"), nil
	case object.Unit:
		return jen.Qual(pathObject, "Nil"), nil
	case object.Integer:
		i := jen.Qual(pathObject, "NewInt").Call(jen.Lit(v.Int64()))
		return i, nil
	case object.Float:
		f := jen.Qual(pathObject, "Float").Call(jen.Lit(float64(v)))
		return f, nil
	case object.String:
		s := jen.Qual(pathObject, "String").Call(jen.Lit(string(v)))
		return s, nil
	}
	return nil, fmt.Errorf("cannot transpile literal of type %s", obj.TypeName())
}

func (g *generator) transpileListLiteral(list *ast.ListLiteral, onError errHandler) ([]jen.Code, *jen.Statement, error) {
	preStmts, elements, err := g.transpileExpressions(list.Elements, onError)
	if err != nil {
		return nil, nil, err
	}

	return preStmts, jen.Qual(pathObject, "NewListOf").Call(elements...), nil
}

func (g *generator) transpileIndexExpression(expr *ast.IndexExpression, onError errHandler) ([]jen.Code, *jen.Statement, error) {
	objPre, obj, err := g.transpileExpression(expr.Object, onError)
	if err != nil {
		return nil, nil, err
	}
	idxPre, idx, native, err := g.transpileIndexOperand(expr.Index, onError)
	if err != nil {
		return nil, nil, err
	}
	preStmts, codes := g.sequence([]operand{
		{expr: expr.Object, pre: objPre, code: obj, native: tyDynamic},
		{expr: expr.Index, pre: idxPre, code: idx, native: nativeIf(native, tyInt)},
	})
	obj, idx = codes[0], codes[1]

	tmpVar := g.localName("tmp")
	errVar := g.localName("err")
	var call *jen.Statement
	if native {
		call = jen.Qual(pathObject, "IndexInt").Call(obj, idx)
	} else {
		call = jen.Add(obj).Dot("Index").Call(idx)
	}
	preStmts = append(preStmts,
		jen.List(jen.Id(tmpVar), jen.Id(errVar)).Op(":=").Add(call),
		jen.If(jen.Id(errVar).Op("!=").Nil()).Block(onError(errVar)),
	)
	return preStmts, jen.Id(tmpVar), nil
}

// transpileSliceExpression renders `obj[low:high]` as a call to object.Slice,
// which takes a nil bound for one the source omitted.
func (g *generator) transpileSliceExpression(expr *ast.SliceExpression, onError errHandler) ([]jen.Code, *jen.Statement, error) {
	objPre, obj, err := g.transpileExpression(expr.Object, onError)
	if err != nil {
		return nil, nil, err
	}
	ops := []operand{{expr: expr.Object, pre: objPre, code: obj, native: tyDynamic}}
	for _, bound := range []ast.Expression{expr.Low, expr.High} {
		if bound == nil {
			ops = append(ops, operand{code: jen.Nil(), native: tyDynamic})
			continue
		}
		pre, code, err := g.transpileExpression(bound, onError)
		if err != nil {
			return nil, nil, err
		}
		ops = append(ops, operand{expr: bound, pre: pre, code: code, native: tyDynamic})
	}
	preStmts, codes := g.sequence(ops)
	obj, bounds := codes[0], codes[1:]

	tmpVar := g.localName("tmp")
	errVar := g.localName("err")
	preStmts = append(preStmts,
		jen.List(jen.Id(tmpVar), jen.Id(errVar)).Op(":=").Qual(pathObject, "Slice").Call(obj, bounds[0], bounds[1]),
		jen.If(jen.Id(errVar).Op("!=").Nil()).Block(onError(errVar)),
	)
	return preStmts, jen.Id(tmpVar), nil
}

// transpileIndexOperand renders the index of `obj[index]` or `obj[index] = v`.
// An index that is statically an integer stays a native int64 and native
// reports true, so the caller can reach for object.IndexInt / SetIndexInt and
// skip both the boxing and the interface dispatch (without this matmul runs
// about 13% slower, even though boxing a small Int does not allocate);
// anything else is boxed as usual.
func (g *generator) transpileIndexOperand(index ast.Expression, onError errHandler) (pre []jen.Code, code *jen.Statement, native bool, err error) {
	if g.nativeTypeOf(index) == tyInt {
		pre, code, err = g.emitNative(index, onError)
		return pre, code, true, err
	}
	pre, code, err = g.transpileExpression(index, onError)
	return pre, code, false, err
}

func (g *generator) transpileDictLiteral(dict *ast.DictLiteral, onError errHandler) ([]jen.Code, *jen.Statement, error) {
	var preStmts []jen.Code

	dictVar := g.localName("dict")
	preStmts = append(preStmts,
		jen.Id(dictVar).Op(":=").Qual(pathObject, "NewDictCap").Call(jen.Lit(len(dict.Elements))),
	)

	for _, elem := range dict.Elements {
		keyPre, key, err := g.transpileExpression(elem.Key, onError)
		if err != nil {
			return nil, nil, err
		}
		valuePre, value, err := g.transpileExpression(elem.Value, onError)
		if err != nil {
			return nil, nil, err
		}
		pre, codes := g.sequence([]operand{
			{expr: elem.Key, pre: keyPre, code: key, native: tyDynamic},
			{expr: elem.Value, pre: valuePre, code: value, native: tyDynamic},
		})
		key, value = codes[0], codes[1]
		preStmts = append(preStmts, pre...)
		errVar := g.localName("err")
		preStmts = append(preStmts,
			jen.If(
				jen.Id(errVar).Op(":=").Id(dictVar).Dot("Set").Call(key, value),
				jen.Id(errVar).Op("!=").Nil(),
			).Block(onError(errVar)),
		)
	}

	return preStmts, jen.Id(dictVar), nil
}

func (g *generator) transpileMemberExpression(expr *ast.MemberExpression, onError errHandler) ([]jen.Code, *jen.Statement, error) {
	// `self.field` inside a method is a plain Go field read on the receiver:
	// no GetAttr dispatch, no error path.
	if info, ok := g.selfMember(expr.Object, expr.Property); ok && info.fields[expr.Property] {
		return nil, jen.Id(info.receiver).Dot(fieldGoName(expr.Property)), nil
	}

	objPre, obj, err := g.transpileExpression(expr.Object, onError)
	if err != nil {
		return nil, nil, err
	}

	tmpVar := g.localName("attr")
	errVar := g.localName("err")
	preStmts := append(objPre,
		jen.List(jen.Id(tmpVar), jen.Id(errVar)).Op(":=").Parens(jen.Add(obj)).Dot("GetAttr").Call(jen.Lit(expr.Property)),
		jen.If(jen.Id(errVar).Op("!=").Nil()).Block(onError(errVar)),
	)
	return preStmts, jen.Id(tmpVar), nil
}

func (g *generator) transpileExpression(expr ast.Expression, onError errHandler) ([]jen.Code, *jen.Statement, error) {
	// If the whole subtree evaluates natively, emit it as one Go expression and
	// box the result once, instead of one interface call and one allocation per
	// operator. Callers that can consume the unboxed value (declarations,
	// assignments, conditions) check for this themselves before calling here.
	if t := g.nativeTypeOf(expr); t.native() {
		pre, code, err := g.emitNative(expr, onError)
		if err != nil {
			return nil, nil, err
		}
		return pre, box(code, t), nil
	}

	switch v := expr.(type) {
	case *ast.Literal:
		obj, err := transpileObject(v.Value)
		if err != nil {
			return nil, nil, err
		}
		return nil, obj, nil
	case *ast.Identifier:
		if moduleVar, ok := g.moduleBinding(v.Name); ok {
			return nil, jen.Id(moduleVar), nil
		}
		if !g.isUserName(v.Name) && isBuiltinFunction(v.Name) {
			return nil, jen.Id("builtin").Dot("Members").Index(jen.Lit(v.Name)), nil
		}
		return nil, jen.Id(v.Name), nil
	case *ast.CallExpression:
		argPreStmts, call, err := g.transpileCallExpression(v, onError)
		if err != nil {
			return nil, nil, err
		}
		tmpVar := g.localName("tmp")
		errVar := g.localName("err")
		preStmts := append(argPreStmts,
			jen.List(jen.Id(tmpVar), jen.Id(errVar)).Op(":=").Add(call),
			jen.If(jen.Id(errVar).Op("!=").Nil()).Block(onError(errVar)),
		)
		return preStmts, jen.Id(tmpVar), nil
	case *ast.BinaryOperation:
		return g.transpileBinaryOperation(v, onError)
	case *ast.UnaryOperation:
		return g.transpileUnaryOperation(v, onError)
	case *ast.Interpolation:
		return g.transpileInterpolation(v, onError)
	case *ast.Format:
		return g.transpileFormat(v, onError)
	case *ast.ListLiteral:
		return g.transpileListLiteral(v, onError)
	case *ast.DictLiteral:
		return g.transpileDictLiteral(v, onError)
	case *ast.IndexExpression:
		return g.transpileIndexExpression(v, onError)
	case *ast.SliceExpression:
		return g.transpileSliceExpression(v, onError)
	case *ast.Unpacked:
		return nil, jen.Id(g.unpacked).Index(jen.Lit(v.Index)), nil
	case *ast.MemberExpression:
		return g.transpileMemberExpression(v, onError)
	case *ast.FunctionLiteral:
		return g.transpileFunctionLiteral(v)
	}
	return nil, nil, fmt.Errorf("%s: cannot transpile expression of type %T", expr.Position(), expr)
}

func (g *generator) transpileExpressions(exprs []ast.Expression, onError errHandler) ([]jen.Code, []jen.Code, error) {
	ops := make([]operand, len(exprs))
	for i, expr := range exprs {
		pre, code, err := g.transpileExpression(expr, onError)
		if err != nil {
			return nil, nil, err
		}
		ops[i] = operand{expr: expr, pre: pre, code: code, native: tyDynamic}
	}
	pre, codes := g.sequence(ops)
	return pre, codesOf(codes), nil
}

// windowedCallArgs stores a call's evaluated arguments into the windows
// reserveArgs gave the call site and passes those windows as the call's
// CallArgs. Each store is a statement of its own, after the statements the
// arguments needed, in argument order.
func (g *generator) windowedCallArgs(args []ast.CallArgument, codes []*jen.Statement, preStmts []jen.Code, base, kwBase int) ([]jen.Code, *jen.Statement, error) {
	w := &g.body.args
	p, k := base, kwBase
	for i, arg := range args {
		if arg.Kind == ast.CallArgumentKeyword {
			if k == kwBase {
				preStmts = append(preStmts, ensureWindow(w.kwVar, w.kwLen, jen.Qual(pathObject, "KwArg")))
			}
			preStmts = append(preStmts, jen.Id(w.kwVar).Index(jen.Lit(k)).Op("=").Qual(pathObject, "KwArg").Values(
				jen.Id("Name").Op(":").Lit(arg.Name),
				jen.Id("Value").Op(":").Add(codes[i]),
			))
			k++
			continue
		}
		if p == base {
			preStmts = append(preStmts, ensureWindow(w.posVar, w.posLen, jen.Qual(pathObject, "Object")))
		}
		preStmts = append(preStmts, jen.Id(w.posVar).Index(jen.Lit(p)).Op("=").Add(codes[i]))
		p++
	}
	fields := jen.Dict{}
	if p > base {
		fields[jen.Id("Positional")] = jen.Id(w.posVar).Index(jen.Lit(base), jen.Lit(p), jen.Lit(p))
	}
	if k > kwBase {
		fields[jen.Id("Keyword")] = jen.Id(w.kwVar).Index(jen.Lit(kwBase), jen.Lit(k), jen.Lit(k))
	}
	return preStmts, jen.Qual(pathObject, "CallArgs").Values(fields), nil
}

func (g *generator) transpileCallArguments(args []ast.CallArgument, onError errHandler) ([]jen.Code, *jen.Statement, error) {
	// Fast path: without * and ** the whole argument list is known here, so it
	// can be one composite literal instead of a callArgs temporary plus an
	// append or AddKeyword statement per argument. Beyond the statements it
	// saves, this is what keeps the argument slice on the stack: a value that
	// is only ever built and passed does not escape, while one that is
	// assigned to a local and mutated does.
	//
	// Duplicate keyword names are the one case that still needs AddKeyword,
	// which raises the same error both backends raise.
	staticShape := true
	seenKeyword := make(map[string]bool, len(args))
	for _, arg := range args {
		switch arg.Kind {
		case ast.CallArgumentPositional:
		case ast.CallArgumentKeyword:
			if seenKeyword[arg.Name] {
				staticShape = false
			}
			seenKeyword[arg.Name] = true
		default:
			staticShape = false
		}
		if !staticShape {
			break
		}
	}
	if staticShape {
		n := 0
		for _, arg := range args {
			if arg.Kind == ast.CallArgumentPositional {
				n++
			}
		}
		base, kwBase, windowed := g.reserveArgs(n, len(args)-n)
		ops := make([]operand, len(args))
		for i, arg := range args {
			argPreStmts, argExpr, err := g.transpileExpression(arg.Expr, onError)
			if err != nil {
				return nil, nil, err
			}
			ops[i] = operand{expr: arg.Expr, pre: argPreStmts, code: argExpr, native: tyDynamic}
		}
		preStmts, codes := g.sequence(ops)
		if windowed {
			return g.windowedCallArgs(args, codes, preStmts, base, kwBase)
		}
		positional := make([]jen.Code, 0, len(args))
		keyword := make([]jen.Code, 0, len(args))
		for i, arg := range args {
			argExpr := codes[i]
			if arg.Kind == ast.CallArgumentKeyword {
				keyword = append(keyword, jen.Values(
					jen.Id("Name").Op(":").Lit(arg.Name),
					jen.Id("Value").Op(":").Add(argExpr),
				))
				continue
			}
			positional = append(positional, argExpr)
		}
		fields := jen.Dict{}
		if len(positional) > 0 {
			fields[jen.Id("Positional")] = jen.Qual(pathObject, "Args").Values(positional...)
		}
		if len(keyword) > 0 {
			fields[jen.Id("Keyword")] = jen.Qual(pathObject, "Kwargs").Values(keyword...)
		}
		return preStmts, jen.Qual(pathObject, "CallArgs").Values(fields), nil
	}

	callArgsVar := g.localName("callArgs")
	allPreStmts := []jen.Code{
		jen.Id(callArgsVar).Op(":=").Qual(pathObject, "CallArgs").Values(),
	}

	for _, arg := range args {
		argPreStmts, argExpr, err := g.transpileExpression(arg.Expr, onError)
		if err != nil {
			return nil, nil, err
		}
		allPreStmts = append(allPreStmts, argPreStmts...)

		switch arg.Kind {
		case ast.CallArgumentPositional:
			allPreStmts = append(allPreStmts,
				jen.Id(callArgsVar).Dot("Positional").Op("=").Append(jen.Id(callArgsVar).Dot("Positional"), argExpr),
			)
		case ast.CallArgumentStarred:
			iterVar := g.localName("iter")
			errVar := g.localName("err")
			allPreStmts = append(allPreStmts,
				jen.List(jen.Id(iterVar), jen.Id(errVar)).Op(":=").Qual(pathObject, "Collect").Call(argExpr),
				jen.If(jen.Id(errVar).Op("!=").Nil()).Block(onError(errVar)),
				jen.Id(callArgsVar).Dot("Positional").Op("=").Append(jen.Id(callArgsVar).Dot("Positional"), jen.Id(iterVar).Op("...")),
			)
		case ast.CallArgumentKeyword:
			// Duplicate detection lives in AddKeyword, shared with the
			// interpreter.
			errVar := g.localName("err")
			allPreStmts = append(allPreStmts,
				jen.If(
					jen.Id(errVar).Op(":=").Id(callArgsVar).Dot("AddKeyword").Call(jen.Lit(arg.Name), argExpr),
					jen.Id(errVar).Op("!=").Nil(),
				).Block(onError(errVar)),
			)
		case ast.CallArgumentKeywordUnpack:
			// Dict/key validation and duplicate detection live in
			// UnpackKeywords, shared with the interpreter.
			errVar := g.localName("err")
			allPreStmts = append(allPreStmts,
				jen.If(
					jen.Id(errVar).Op(":=").Id(callArgsVar).Dot("UnpackKeywords").Call(argExpr),
					jen.Id(errVar).Op("!=").Nil(),
				).Block(onError(errVar)),
			)
		}
	}

	return allPreStmts, jen.Id(callArgsVar), nil
}

func isBuiltinFunction(name string) bool {
	_, ok := extension.BuiltinsModule.Members[name]
	return ok
}

// directBuiltin names the Go function behind a built-in, so a call to it can
// be emitted as a plain Go call instead of a map lookup followed by
// object.Call through a function value. Skipping the function value is also
// what lets the argument list stay on the stack: escape analysis cannot see
// through an indirect call.
//
// fn is the same function the builtins module holds, and
// TestDirectBuiltinsMatchModule checks that pair by pointer, so a rename or a
// re-pointed member cannot make the emitted call go somewhere else.
type directBuiltin struct {
	path string
	name string
	fn   func(object.CallArgs) (object.Object, error)
}

var directBuiltins = map[string]directBuiltin{
	"print":      {pathExtension, "Print", extension.Print},
	"eprint":     {pathExtension, "Eprint", extension.Eprint},
	"spawn":      {pathObject, "Spawn", object.Spawn},
	"wait_any":   {pathObject, "WaitAny", object.WaitAny},
	"range":      {pathExtension, "Range", extension.Range},
	"max":        {pathExtension, "Max", extension.Max},
	"min":        {pathExtension, "Min", extension.Min},
	"sum":        {pathExtension, "Sum", extension.Sum},
	"compare":    {pathExtension, "Compare", extension.Compare},
	"hash":       {pathExtension, "Hash", extension.Hash},
	"type_of":    {pathExtension, "TypeOf", extension.TypeOf},
	"attributes": {pathExtension, "Attributes", extension.Attributes},
	"format":     {pathExtension, "Format", extension.Format},
	"input":      {pathExtension, "Input", extension.Input},
	"Int":        {pathObject, "IntConstructor", object.IntConstructor},
	"Float":      {pathObject, "FloatConstructor", object.FloatConstructor},
	"String":     {pathObject, "StringConstructor", object.StringConstructor},
	"Bytes":      {pathObject, "BytesConstructor", object.BytesConstructor},
	"Bool":       {pathObject, "BoolConstructor", object.BoolConstructor},
	"List":       {pathObject, "ListConstructor", object.ListConstructor},
	"Dict":       {pathObject, "DictConstructor", object.DictConstructor},
	"Chan":       {pathObject, "ChanConstructor", object.ChanConstructor},
	"Function":   {pathObject, "FunctionConstructor", object.FunctionConstructor},
}

func (g *generator) transpileCallExpression(call *ast.CallExpression, onError errHandler) ([]jen.Code, *jen.Statement, error) {
	if ident, ok := call.Callee.(*ast.Identifier); ok {
		if pre, direct, lowered, err := g.tryDirectCall(ident.Name, call.Args, onError); lowered || err != nil {
			return pre, direct, err
		}
	}

	argPreStmts, args, err := g.transpileCallArguments(call.Args, onError)
	if err != nil {
		return nil, nil, err
	}

	if ident, ok := call.Callee.(*ast.Identifier); ok {
		var callee *jen.Statement
		if mapped, ok := g.moduleBinding(ident.Name); ok {
			callee = jen.Id(mapped)
		} else if !g.isUserName(ident.Name) && isBuiltinFunction(ident.Name) {
			if direct, ok := directBuiltins[ident.Name]; ok {
				return argPreStmts, jen.Qual(direct.path, direct.name).Call(args), nil
			}
			callee = jen.Id("builtin").Dot("Members").Index(jen.Lit(ident.Name))
		} else if t := g.nativeTypeOf(ident); t.native() {
			// A variable inferred as Int, Float or Bool is boxed, so calling
			// it raises object.Call's TypeError as in the interpreter.
			var pre []jen.Code
			if pre, callee, err = g.transpileExpression(ident, onError); err != nil {
				return nil, nil, err
			}
			argPreStmts = append(pre, argPreStmts...)
		} else {
			callee = jen.Id(ident.Name)
		}
		// The callee is read before the arguments are evaluated.
		var pre []jen.Code
		if g.argsMayHaveEffects(call.Args) {
			pre, callee = g.captureValue(nil, callee, tyDynamic)
		}
		return append(pre, argPreStmts...), jen.Qual(pathObject, "Call").Call(callee, args), nil
	}

	if member, ok := call.Callee.(*ast.MemberExpression); ok {
		// `self.method(...)` inside a method calls the sibling's Go wrapper
		// directly. A field of the same name would take precedence at
		// runtime (GetAttr checks fields first), so it stays generic then.
		if info, isSelf := g.selfMember(member.Object, member.Property); isSelf && !info.fields[member.Property] {
			if wrapper, isMethod := info.methods[member.Property]; isMethod {
				return argPreStmts, jen.Id(info.receiver).Dot(wrapper).Call(args), nil
			}
		}
		objPre, obj, err := g.transpileExpression(member.Object, onError)
		if err != nil {
			return nil, nil, err
		}
		// object.CallMethod runs a method without materializing the bound
		// function that GetAttr would have to allocate. It falls back to
		// GetAttr itself for anything that is not a method, so a field
		// holding a function still works and error messages are unchanged.
		// The receiver is read before the arguments are evaluated.
		if g.argsMayHaveEffects(call.Args) && !g.stableCode(member.Object) {
			objPre, obj = g.captureValue(objPre, obj, tyDynamic)
		}
		preStmts := append(objPre, argPreStmts...)
		return preStmts, jen.Qual(pathObject, "CallMethod").Call(obj, jen.Lit(member.Property), args), nil
	}

	calleePre, callee, err := g.transpileExpression(call.Callee, onError)
	if err != nil {
		return nil, nil, err
	}
	if g.argsMayHaveEffects(call.Args) && !g.stableCode(call.Callee) {
		calleePre, callee = g.captureValue(calleePre, callee, tyDynamic)
	}
	preStmts := append(calleePre, argPreStmts...)
	return preStmts, jen.Qual(pathObject, "Call").Call(callee, args), nil
}

// transpileFormat applies a part's format specifier, rebuilt as a Go
// composite literal of the fields that differ from the zero value.
func (g *generator) transpileFormat(f *ast.Format, onError errHandler) ([]jen.Code, *jen.Statement, error) {
	pre, value, err := g.transpileExpression(f.Value, onError)
	if err != nil {
		return nil, nil, err
	}
	s := f.Spec
	fields := jen.Dict{}
	if s.Fill != 0 {
		fields[jen.Id("Fill")] = jen.LitRune(s.Fill)
	}
	if s.Align != 0 {
		fields[jen.Id("Align")] = jen.LitByte(s.Align)
	}
	if s.Plus {
		fields[jen.Id("Plus")] = jen.True()
	}
	if s.Zero {
		fields[jen.Id("Zero")] = jen.True()
	}
	if s.Width != 0 {
		fields[jen.Id("Width")] = jen.Lit(s.Width)
	}
	if s.Comma {
		fields[jen.Id("Comma")] = jen.True()
	}
	if s.Precision != 0 {
		fields[jen.Id("Precision")] = jen.Lit(s.Precision)
	}
	if s.Type != 0 {
		fields[jen.Id("Type")] = jen.LitByte(s.Type)
	}
	tmpVar := g.localName("tmp")
	errVar := g.localName("err")
	pre = append(pre,
		jen.List(jen.Id(tmpVar), jen.Id(errVar)).Op(":=").Qual(pathObject, "FormatSpec").Values(fields).Dot("Apply").Call(value),
		jen.If(jen.Id(errVar).Op("!=").Nil()).Block(onError(errVar)),
	)
	return pre, jen.Id(tmpVar), nil
}

// transpileInterpolation evaluates the parts of a string literal with
// `{expression}` parts left to right and joins them with object.Interpolate.
// Its code is generated with the literal as the error position, so an error
// in a part is reported at the literal, as the interpreter does.
func (g *generator) transpileInterpolation(interp *ast.Interpolation, onError errHandler) ([]jen.Code, *jen.Statement, error) {
	saved := g.errorPos
	g.errorPos = interp.Position()
	defer func() { g.errorPos = saved }()
	// Each expression's value is taken into a local before the next part
	// runs, so a later part with side effects cannot change what an earlier
	// one read: the parts are evaluated strictly left to right.
	var pre []jen.Code
	var parts []jen.Code
	for _, part := range interp.Parts {
		partPre, value, err := g.transpileExpression(part, onError)
		if err != nil {
			return nil, nil, err
		}
		pre = append(pre, partPre...)
		if _, constant := part.(*ast.Literal); constant {
			parts = append(parts, value)
			continue
		}
		partVar := g.localName("part")
		pre = append(pre, jen.Id(partVar).Op(":=").Add(value))
		parts = append(parts, jen.Id(partVar))
	}
	tmpVar := g.localName("tmp")
	errVar := g.localName("err")
	pre = append(pre,
		jen.List(jen.Id(tmpVar), jen.Id(errVar)).Op(":=").Qual(pathObject, "Interpolate").Call(parts...),
		jen.If(jen.Id(errVar).Op("!=").Nil()).Block(onError(errVar)),
	)
	return pre, jen.Id(tmpVar), nil
}

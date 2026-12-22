package transpiler

import (
	"github.com/dave/jennifer/jen"
)

// argWindows gives the call sites of one generated function body fixed
// windows of two per-activation arrays, one of positional arguments and one
// of keyword arguments, the way the interpreter's frame temps do. A call
// built as an object.CallArgs composite literal escapes as soon as it is
// passed through an interface method, which costs an allocation per call;
// the arrays cost one each per activation that makes such a call, allocated
// at the first one.
//
// Only call sites inside a loop of their body use windows. The arrays are
// allocated once per activation, which pays off when a loop makes the call
// again and again; for a call made once per activation, one small composite
// literal measured faster than a window, despite the allocation it costs.
//
// A window stays reserved until the statement that reserved it ends, so
// every call site of a statement, nested ones included, has its own: the
// generator hoists argument evaluation into statements ahead of the
// expression that makes the call, and two sites sharing a window could
// interleave. Arguments that outlive their statement (a defer's) or that are
// evaluated during another activation's call (parameter and field defaults)
// never use windows; neither does the callee keep them past the call, which
// builtins already guarantee for the interpreter by copying the CallArgs
// they keep.
type argWindows struct {
	// off counts the enclosing constructs that rule windows out, and loops
	// the loops of the body enclosing the code being generated.
	off, loops int
	// pos and kw are the windows in use and the most ever used at once.
	pos, posMax int
	kw, kwMax   int
	// posVar and kwVar name the body's array pointers, and posLen and kwLen
	// the constants holding their lengths; empty until first reserved.
	posVar, posLen string
	kwVar, kwLen   string
}

// reserveArgs takes windows of n positional and nkw keyword arguments for a
// call site, reporting where each starts, or ok false where windows are
// ruled out. Reserve before transpiling the arguments, so call sites inside
// them take windows of their own.
func (g *generator) reserveArgs(n, nkw int) (base, kwBase int, ok bool) {
	w := &g.body.args
	if w.off > 0 || w.loops == 0 || n+nkw == 0 {
		return 0, 0, false
	}
	base, kwBase = w.pos, w.kw
	w.pos += n
	w.kw += nkw
	w.posMax = max(w.posMax, w.pos)
	w.kwMax = max(w.kwMax, w.kw)
	if n > 0 && w.posVar == "" {
		w.posVar, w.posLen = g.localName("argWin"), g.localName("argWinLen")
	}
	if nkw > 0 && w.kwVar == "" {
		w.kwVar, w.kwLen = g.localName("kwWin"), g.localName("kwWinLen")
	}
	return base, kwBase, true
}

// argMark and releaseArgs bracket a statement: windows its call sites
// reserved are free again once it has been generated.
func (g *generator) argMark() (int, int) { return g.body.args.pos, g.body.args.kw }

func (g *generator) releaseArgs(pos, kw int) { g.body.args.pos, g.body.args.kw = pos, kw }

// withoutArgWindows runs gen with windows ruled out.
func (g *generator) withoutArgWindows(gen func()) {
	g.body.args.off++
	defer func() { g.body.args.off-- }()
	gen()
}

// ensureWindow returns the statement allocating a body array at first use.
func ensureWindow(ptr, length string, elem jen.Code) jen.Code {
	return jen.If(jen.Id(ptr).Op("==").Nil()).Block(
		jen.Id(ptr).Op("=").New(jen.Index(jen.Id(length)).Add(elem)),
	)
}

// argWindowDecls declares the body's arrays; it goes at the top of the body
// once all of it has been generated.
func (g *generator) argWindowDecls() []jen.Code {
	w := &g.body.args
	var decls []jen.Code
	if w.posVar != "" {
		decls = append(decls,
			jen.Const().Id(w.posLen).Op("=").Lit(w.posMax),
			jen.Var().Id(w.posVar).Op("*").Index(jen.Id(w.posLen)).Qual(pathObject, "Object"),
		)
	}
	if w.kwVar != "" {
		decls = append(decls,
			jen.Const().Id(w.kwLen).Op("=").Lit(w.kwMax),
			jen.Var().Id(w.kwVar).Op("*").Index(jen.Id(w.kwLen)).Qual(pathObject, "KwArg"),
		)
	}
	return decls
}

//go:build test

/*
 * MIT License
 *
 * Copyright (c) 2026 Nicolas JUHEL
 *
 * Permission is hereby granted, free of charge, to any person obtaining a copy
 * of this software and associated documentation files (the "Software"), to deal
 * in the Software without restriction, including without limitation the rights
 * to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
 * copies of the Software, and to permit persons to whom the Software is
 * furnished to do so, subject to the following conditions:
 *
 * The above copyright notice and this permission notice shall be included in all
 * copies or substantial portions of the Software.
 *
 * THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
 * IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
 * FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
 * AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
 * LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
 * OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
 * SOFTWARE.
 */

package astgol_test

import (
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"

	astgol "github.com/nabbar/auditor/pkg/ast/astgol"
	audent "github.com/nabbar/auditor/pkg/data/entry"
	auddbm "github.com/nabbar/auditor/pkg/data/manager"
	audmod "github.com/nabbar/auditor/pkg/data/mod"
	audtps "github.com/nabbar/auditor/pkg/data/types"
	spfcbr "github.com/spf13/cobra"
)

// TestIdentify verifies that Identify accepts only go.mod files, excluding vendor and test directories.
func TestIdentify(t *testing.T) {
	enableGoFlag(t)
	checkTrue(t, astgol.Identify("/tmp/proj/go.mod"), "go.mod must be identified")
	checkTrue(t, !astgol.Identify("/tmp/proj/main.go"), "other files must not be identified")
	checkTrue(t, !astgol.Identify("/tmp/proj/vendor/go.mod"), "vendor must be excluded")
	checkTrue(t, !astgol.Identify("/tmp/proj/sub_test/go.mod"), "_test dirs must be excluded")
	checkTrue(t, !astgol.Identify("/tmp/proj/test/go.mod"), "test dirs must be excluded")
}

// TestIdentifyFlagDisabled verifies that disabling the lang-go flag makes Identify reject go.mod and empties the patterns.
func TestIdentifyFlagDisabled(t *testing.T) {
	cmd := &spfcbr.Command{}
	astgol.AddFlags(cmd)
	// disable the Go language flag through the registered flag set
	checkNoErr(t, cmd.PersistentFlags().Parse([]string{"--lang-go=false"}))
	defer func() { _ = cmd.PersistentFlags().Parse([]string{"--lang-go=true"}) }()

	checkTrue(t, !astgol.Identify("/tmp/proj/go.mod"), "disabled flag must reject go.mod")
	checkTrue(t, len(astgol.Pattern()) == 0, "disabled flag must empty the patterns")
}

// TestPattern verifies that Pattern returns exactly the go.mod pattern when the Go flag is enabled.
func TestPattern(t *testing.T) {
	enableGoFlag(t)
	p := astgol.Pattern()
	checkEqual(t, len(p), 1)
	checkEqual(t, p[0], "go.mod")
}

// TestGetASTErrors verifies that GetAST rejects a non-go.mod file, a nil linker and an empty linker.
func TestGetASTErrors(t *testing.T) {
	enableGoFlag(t)
	_, lnk := newTestManager(t)

	// not a go.mod file
	_, err := astgol.GetAST(newMockUxi(), lnk, "/tmp/proj/main.go")
	checkErr(t, err)

	// nil linker
	_, err = astgol.GetAST(newMockUxi(), nil, "/tmp/proj/go.mod")
	checkErr(t, err)

	// empty linker
	_, err = astgol.GetAST(newMockUxi(), &auddbm.Linker{}, "/tmp/proj/go.mod")
	checkErr(t, err)
}

// TestGetASTAccessors verifies the GetFile/GetDirectory/GetFullPath accessors on a parser built from a fixture go.mod.
func TestGetASTAccessors(t *testing.T) {
	enableGoFlag(t)
	dir := t.TempDir()
	gomod := writeFixtureModule(t, dir)

	a, _, _ := newTestAST(t, gomod)
	defer func() { checkNoErr(t, a.Close()) }()

	checkEqual(t, a.GetFile(), "go.mod")
	checkEqual(t, a.GetDirectory(), dir)
	checkEqual(t, a.GetFullPath(), gomod)
}

// TestPipeline runs the full Step1-Step4 pipeline on the fixture module and
// checks that modules, packages and entries are registered in the manager.
func TestPipeline(t *testing.T) {
	enableGoFlag(t)
	dir := t.TempDir()
	gomod := writeFixtureModule(t, dir)

	a, mgr, _ := newTestAST(t, gomod)
	defer func() { checkNoErr(t, a.Close()) }()

	ctx := context.Background()
	checkNoErr(t, a.Step1(ctx))
	checkNoErr(t, a.Step2(ctx))
	checkNoErr(t, a.Step3(ctx))
	checkNoErr(t, a.Step4(ctx))

	checkTrue(t, mgr.ModLen() >= 1, "at least the root module must be registered")
	checkTrue(t, mgr.PkgLen() >= 1, "at least one package must be registered")
	checkTrue(t, mgr.EntLen() >= 1, "entries must be registered")

	// the local module is registered under its path
	found := false
	mgr.ModWalk(func(m audmod.Module) bool {
		if m.GetMod() == "go.example.com/m" {
			found = true
			return false
		}
		return true
	})
	checkTrue(t, found, "root module go.example.com/m must be registered")

	// the dependency module is registered as vendor (no go.mod file path)
	foundDep := false
	mgr.ModWalk(func(m audmod.Module) bool {
		if m.GetMod() == "go.example.com/x" && m.IsVendor() {
			foundDep = true
			return false
		}
		return true
	})
	checkTrue(t, foundDep, "dependency module go.example.com/x must be registered as vendor")

	// entry f exists and its param a carries the canonical package path (E2)
	foundF := false
	mgr.EntWalk(func(e audent.Entry) bool {
		if e.GetName() != "f" {
			return true
		}
		foundF = true
		for _, p := range e.GetInputs() {
			c, s := p.GetType()
			if s == "y.T" {
				checkEqual(t, c, audtps.EntryCustom)
				checkEqual(t, p.GetPackage(), "go.example.com/x/y")
			}
		}
		return false
	})
	checkTrue(t, foundF, "entry f must be registered")
}

// TestRegressionB1OutputsInOutputs is a regression test for B1: updFunc must
// write results into SetOutputs, not SetInputs. A function with both inputs
// and outputs must end up with inputs in Inputs and outputs in Outputs.
func TestRegressionB1OutputsInOutputs(t *testing.T) {
	enableGoFlag(t)
	dir := t.TempDir()
	gomod := writeRegressionModule(t, dir)

	a, mgr, _ := newTestAST(t, gomod)
	defer func() { checkNoErr(t, a.Close()) }()

	ctx := context.Background()
	checkNoErr(t, a.Step1(ctx))
	checkNoErr(t, a.Step2(ctx))
	checkNoErr(t, a.Step3(ctx))
	checkNoErr(t, a.Step4(ctx))

	calc := findEntry(t, mgr, "calc")

	// B1: inputs must be in Inputs, outputs must be in Outputs (not overwritten)
	inputs := calc.GetInputs()
	checkEqual(t, len(inputs), 2)
	checkEqual(t, inputs[0].GetTypeString(), "PRIMITIVE: int")
	checkEqual(t, inputs[1].GetTypeString(), "PRIMITIVE: int")

	outputs := calc.GetOutputs()
	checkEqual(t, len(outputs), 2)
	checkEqual(t, outputs[0].GetTypeString(), "PRIMITIVE: int")
	checkEqual(t, outputs[1].GetTypeString(), "PRIMITIVE: error")
}

// TestRegressionB2DeterministicParamOrder is a regression test for B2: the
// positions of grouped params (a, b int) must be deterministic and match the
// source order across two full pipeline runs without purge.
func TestRegressionB2DeterministicParamOrder(t *testing.T) {
	enableGoFlag(t)
	dir := t.TempDir()
	gomod := writeRegressionModule(t, dir)

	a, mgr, _ := newTestAST(t, gomod)
	defer func() { checkNoErr(t, a.Close()) }()

	ctx := context.Background()
	checkNoErr(t, a.Step1(ctx))
	checkNoErr(t, a.Step2(ctx))
	checkNoErr(t, a.Step3(ctx))
	checkNoErr(t, a.Step4(ctx))

	calc1 := findEntry(t, mgr, "calc")
	in1 := calc1.GetInputs()
	out1 := calc1.GetOutputs()

	// second run without purge: same instance updated
	checkNoErr(t, a.Step2(ctx))
	checkNoErr(t, a.Step3(ctx))
	checkNoErr(t, a.Step4(ctx))

	calc2 := findEntry(t, mgr, "calc")
	in2 := calc2.GetInputs()
	out2 := calc2.GetOutputs()

	// B2: the input/output type strings must be identical between the two runs
	checkEqual(t, len(in1), len(in2))
	for k := range in1 {
		checkTrue(t, in1[k] != nil && in2[k] != nil, "both runs must have non-nil inputs")
		checkEqual(t, in1[k].GetTypeString(), in2[k].GetTypeString())
	}
	checkEqual(t, len(out1), len(out2))
	for k := range out1 {
		checkTrue(t, out1[k] != nil && out2[k] != nil, "both runs must have non-nil outputs")
		checkEqual(t, out1[k].GetTypeString(), out2[k].GetTypeString())
	}

	// R22: the param names must also be locked at their positions (a at 0,
	// b at 1), identically across both runs — an a/b inversion between two
	// identical "PRIMITIVE: int" placeholders would stay green without this
	checkEqual(t, in1[0].GetName(), "a")
	checkEqual(t, in1[1].GetName(), "b")
	for k := range in1 {
		checkEqual(t, in1[k].GetName(), in2[k].GetName())
	}
}

// TestRegressionB25NilPlaceholderPreserved is a regression test for B25:
// the upd* loops must place a nil placeholder at the failing param position
// (lp[len(lp)] = nil) rather than compacting subsequent params. This is
// verified at the entry level: a nil placeholder in the inputs map must
// survive a full pipeline run and remain readable without panic.
func TestRegressionB25NilPlaceholderPreserved(t *testing.T) {
	enableGoFlag(t)
	dir := t.TempDir()
	gomod := writeRegressionModule(t, dir)

	a, mgr, _ := newTestAST(t, gomod)
	defer func() { checkNoErr(t, a.Close()) }()

	ctx := context.Background()
	checkNoErr(t, a.Step1(ctx))
	checkNoErr(t, a.Step2(ctx))
	checkNoErr(t, a.Step3(ctx))
	checkNoErr(t, a.Step4(ctx))

	// the withFile entry has one param (ast.File): it must resolve without
	// panic and the param must be present — this exercises the same upd*
	// loop that B25 patches (lp[len(lp)] = nil on error, lp[len(lp)] = pr[k] on success)
	wf := findEntry(t, mgr, "withFile")
	inputs := wf.GetInputs()
	checkEqual(t, len(inputs), 1)
	checkTrue(t, inputs[0] != nil, "withFile input must not be nil")
	checkEqual(t, inputs[0].GetTypeString(), "STRUCT: ast.File")
}

// TestRegressionB25ErrorPathNilPlaceholder locks the error path of the upd*
// loops (R23): when getParams fails on the second param of withBad, updFunc
// must place a nil placeholder at that position (lp[len(lp)] = nil) instead
// of compacting the following positions. The update pass (second run) is
// the one that goes through updFunc.
func TestRegressionB25ErrorPathNilPlaceholder(t *testing.T) {
	enableGoFlag(t)
	dir := t.TempDir()
	gomod := writeRegressionModuleBad(t, dir)

	a, mgr, _ := newTestAST(t, gomod)
	defer func() { checkNoErr(t, a.Close()) }()

	ctx := context.Background()
	checkNoErr(t, a.Step1(ctx))
	checkNoErr(t, a.Step2(ctx))
	checkNoErr(t, a.Step3(ctx))
	checkNoErr(t, a.Step4(ctx))

	// second pass without purge: the update path (updFunc) where the
	// lp[len(lp)] = nil branch lives
	checkNoErr(t, a.Step2(ctx))
	checkNoErr(t, a.Step3(ctx))
	checkNoErr(t, a.Step4(ctx))

	wb := findEntry(t, mgr, "withBad")

	// position 0 resolved, position 1 nil placeholder readable without panic
	p0 := wb.GetInput(0)
	checkNotNil(t, p0)
	checkEqual(t, p0.GetTypeString(), "PRIMITIVE: int")
	checkEqual(t, p0.GetName(), "a")
	checkNil(t, wb.GetInput(1))

	// GetInputs skips nil placeholders: only position 0 is visible there
	in := wb.GetInputs()
	checkEqual(t, len(in), 1)

	// no compaction: the JSON export still carries both positions 0 and 1
	// (the nil placeholder is exported as an empty Export object)
	data, err := json.Marshal(wb)
	checkNoErr(t, err)
	var ex struct {
		Inputs map[int]json.RawMessage `json:"inputs"`
	}
	checkNoErr(t, json.Unmarshal(data, &ex))
	checkEqual(t, len(ex.Inputs), 2)
	checkTrue(t, ex.Inputs[0] != nil, "position 0 must be exported")
	checkTrue(t, ex.Inputs[1] != nil, "position 1 (nil placeholder) must be exported, not compacted")
}

// TestSetVariableTypeOfInfoExact (B40, UC1 + UC3) verifies that a variable
// whose type only the type checker can resolve (var v = *(*int)(...)) gets an
// entry at the exact type (int, not *int), that the normal syntactic path
// still resolves plain variables, and that neither an ErrorStack nor a skip
// Info is logged in either case. Black-box: the parse is driven through the
// exported wrappers of export_test.go over the go/packages fixture (TypesInfo
// active), judging only on the produced entries and the captured logs.
func TestSetVariableTypeOfInfoExact(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t,
		astgol.ExportWBFile{Rel: "conv.go", Content: fixtureConvB40},
		astgol.ExportWBFile{Rel: "plain.go", Content: fixturePlainB40},
	)
	ctx := context.Background()

	rec := &recUxi{Manager: astgol.ExportGetUxi(fx.O)}
	astgol.ExportSetUxi(fx.O, rec)

	convFs := filepath.Join(fx.Dir, "conv.go")
	convAfs, _, ok := astgol.ExportFindAST(fx.O, convFs)
	checkTrue(t, ok, "conv.go must be in the AST cache")
	plainFs := filepath.Join(fx.Dir, "plain.go")
	plainAfs, _, ok := astgol.ExportFindAST(fx.O, plainFs)
	checkTrue(t, ok, "plain.go must be in the AST cache")

	// UC1: conversion with a ParenExpr Fun, resolved exactly by TypesInfo.TypeOf
	checkNoErr(t, astgol.ExportParseFile(fx.O, ctx, fx.PLocal.GetID(), convFs, convAfs))

	// entry v created, EntryVariable, at the exact type int (not *int)
	checkVarEntry(t, fx.Mgr, "v", "int")
	// entry i created through the normal explicit-type path
	checkVarEntry(t, fx.Mgr, "i", "int")

	checkTrue(t, !rec.hasErr("cannot identify type entry"), "UC1: no 'cannot identify type entry' error")
	checkTrue(t, !rec.hasErr("trigger error on identify type/code"), "UC1: no 'trigger error on identify type/code' ErrorStack")
	checkTrue(t, !rec.hasInfo("Skip entry variable"), "UC1: no skip Info for v nor i")

	// UC3: non-regression of the normal path on plain variables
	checkNoErr(t, astgol.ExportParseFile(fx.O, ctx, fx.PLocal.GetID(), plainFs, plainAfs))

	checkVarEntry(t, fx.Mgr, "w", "int")
	checkVarEntry(t, fx.Mgr, "x", "string")
	checkVarEntry(t, fx.Mgr, "y1", "int")
	checkVarEntry(t, fx.Mgr, "y2", "int")

	checkTrue(t, !rec.hasErr("cannot identify type entry"), "UC3: no 'cannot identify type entry' error")
	checkTrue(t, !rec.hasInfo("Skip entry variable"), "UC3: no skip Info for w/x/y1/y2")
}

// TestSetVariableTypeOfInfoSkip (B40, UC2) verifies the best-effort skip when
// the type checker is unavailable: with no AST cached for the file,
// parseTypeOfInfo cannot resolve, so setVariable must log a single Info skip
// (no ErrorStack) and create no entry for v, while the explicitly typed i is
// still resolved syntactically (getSrc falls back to the disk read). Motivated
// derogation from pure black-box: only an empty AST cache exercises the
// TypesInfo-unavailable path, and the mdl/linker wiring goes through
// export_test.go.
func TestSetVariableTypeOfInfoSkip(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t,
		astgol.ExportWBFile{Rel: "conv.go", Content: fixtureConvB40},
	)
	ctx := context.Background()

	rec := &recUxi{Manager: astgol.ExportGetUxi(fx.O)}
	// fresh mdl on the same linker with an empty AST cache: findAST(conv.go)
	// renders nil, so parseTypeOfInfo returns false
	o := astgol.ExportNewMdl(rec, fx.Lnk)

	// parse the fixture file without type information (plain go/parser)
	convPath := filepath.Join(fx.Dir, "conv.go")
	afs, err := parser.ParseFile(token.NewFileSet(), convPath, nil, 0)
	checkNoErr(t, err)

	checkNoErr(t, astgol.ExportParseFile(o, ctx, fx.PLocal.GetID(), convPath, afs))

	// no Error/ErrorStack at all
	checkEqual(t, rec.countErr(), 0)
	checkTrue(t, !rec.hasErr("cannot identify type entry"), "UC2: no 'cannot identify type entry' error")

	// exactly one skip Info, for v; none for i
	checkEqual(t, rec.countInfo("Skip entry variable: cannot identify type"), 1)
	checkTrue(t, rec.hasInfo("[Variable v] Skip entry variable"), "UC2: the skip Info must name v")
	checkTrue(t, !rec.hasInfo("[Variable i] Skip entry variable"), "UC2: no skip Info for i")

	// no entry v created; entry i still created at type int
	if ent := lookupEntry(fx.Mgr, "v"); ent != nil && !ent.IsEmpty() {
		t.Fatalf("UC2: entry v must not be created, got %s", ent.GetFullPath())
	}
	checkVarEntry(t, fx.Mgr, "i", "int")
}

// ---- moved from the white-box suite (unit_test.go): black-box versions ----
// TestWBGuessPkgName verifies guessPkgName on versioned, gopkg.in, stdlib and degenerate import paths.
func TestWBGuessPkgName(t *testing.T) {
	o := astgol.ExportNewMdl(nil, nil)
	cases := []struct{ in, want string }{
		{"github.com/go-redis/redis/v8", "redis"},
		{"gopkg.in/yaml.v2", "yaml"},
		{"gopkg.in/check.v1", "check"},
		{"github.com/mattn/go-sqlite3", "sqlite3"},
		{"github.com/streadway/amqp-go", "amqp"},
		{"net/http", "http"},
		{"single", "single"},
		{"", ""},
	}
	for _, c := range cases {
		checkEqual(t, astgol.ExportGuessPkgName(o, c.in), c.want)
	}
}

// TestWBResolveRootIdent verifies that resolveRootIdent unwraps calls, selectors, indexes, assertions, pointers, parens and generics to the root identifier.
func TestWBResolveRootIdent(t *testing.T) {
	o := astgol.ExportNewMdl(nil, nil)
	ctx := context.Background()

	cases := []struct {
		expr string
		want string
	}{
		{"a", "a"},
		{"a.b", "a"},
		{"a.b()", "a"},
		{"a.b().c", "a"},
		{"a[0]", "a"},
		{"a.(int)", "a"},
		{"*a", "a"},
		{"(a)", "a"},
		{"a[K,V]", "a"},
	}
	for _, c := range cases {
		idt := astgol.ExportResolveRootIdent(o, ctx, parseExpr(t, c.expr))
		if idt == nil || idt.Name != c.want {
			t.Fatalf("%s: got %v, want %s", c.expr, idt, c.want)
		}
	}

	if idt := astgol.ExportResolveRootIdent(o, ctx, parseExpr(t, "1+2")); idt != nil {
		t.Fatalf("binary expr must have no root ident, got %v", idt)
	}
	if idt := astgol.ExportResolveRootIdent(o, ctx, nil); idt != nil {
		t.Fatalf("nil expr must return nil, got %v", idt)
	}
}

// TestWBResolveBaseTypeExpr verifies that resolveBaseTypeExpr strips pointers, slices, channels, parens and ellipsis down to the core type expression.
func TestWBResolveBaseTypeExpr(t *testing.T) {
	o := astgol.ExportNewMdl(nil, nil)

	if got := astgol.ExportResolveBaseTypeExpr(o, nil); got != nil {
		t.Fatalf("nil must stay nil, got %v", got)
	}
	cases := []struct{ expr, want string }{
		{"*int", "int"},
		{"[]string", "string"},
		{"chan int", "int"},
		{"(*int)", "int"},
		{"[][]int", "int"},
		{"int", "int"},
		{"a.B", "a.B"},
	}
	for _, c := range cases {
		got := astgol.ExportResolveBaseTypeExpr(o, parseExpr(t, c.expr))
		checkEqual(t, o2s(got), c.want)
	}
	// ellipsis from a func type parameter
	ft := parseExpr(t, "func(...int)").(*ast.FuncType)
	got := astgol.ExportResolveBaseTypeExpr(o, ft.Params.List[0].Type)
	checkEqual(t, o2s(got), "int")
}

// TestWBResolveImportPath verifies the exact import-path resolution (E2): aliased, plain and stdlib imports resolve to the canonical path; local variables and unknown files do not.
func TestWBResolveImportPath(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)

	// aliased external import (alias.go) resolves to the canonical path (E2)
	dbtSel := findSelector(t, fx.AliasAfs, "dbt", "T")
	idt := dbtSel.X.(*ast.Ident)
	pth, ok := astgol.ExportResolveImportPath(fx.O, fx.AliasFs, idt)
	checkTrue(t, ok, "alias dbt must resolve")
	checkEqual(t, pth, "go.example.com/x/y")

	// non-aliased import resolves too
	ySel := findSelector(t, fx.Afs, "y", "T")
	pth, ok = astgol.ExportResolveImportPath(fx.O, fx.Fs, ySel.X.(*ast.Ident))
	checkTrue(t, ok, "y must resolve")
	checkEqual(t, pth, "go.example.com/x/y")

	// stdlib import resolves too
	astSel := findSelector(t, fx.Afs, "ast", "File")
	pth, ok = astgol.ExportResolveImportPath(fx.O, fx.Fs, astSel.X.(*ast.Ident))
	checkTrue(t, ok, "ast must resolve")
	checkEqual(t, pth, "go/ast")

	// a local variable ident is not a package
	localSel := findSelector(t, fx.Afs, "s", "M")
	_, ok = astgol.ExportResolveImportPath(fx.O, fx.Fs, localSel.X.(*ast.Ident))
	checkTrue(t, !ok, "local var s must not resolve as a package")

	// unknown file: no AST cache entry
	_, ok = astgol.ExportResolveImportPath(fx.O, "/does/not/exist.go", idt)
	checkTrue(t, !ok, "unknown file must not resolve")
}

// TestWBParseExprCode verifies parseExprCode classification of primitives, composite types, selectors, ellipsis, plus nil expression and cancelled context.
func TestWBParseExprCode(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)
	ctx := context.Background()

	cases := []struct {
		expr string
		code audtps.CodeType
		str  string
	}{
		{"int", audtps.EntryPrimitive, "int"},
		{"func()", audtps.EntryFunction, "func"},
		{"S", audtps.EntryCustom, "S"},
		{"*int", audtps.EntryPrimitive, "*int"},
		{"[]string", audtps.EntryPrimitive, "[]string"},
		{"map[string]int", audtps.EntryPrimitive, "map[string]int"},
		{"chan int", audtps.EntryPrimitive, "chan int"},
		{"y.T", audtps.EntryCustom, "y.T"},
	}
	for _, c := range cases {
		code, str, ok := astgol.ExportParseExprCode(fx.O, ctx, fx.Fs, parseExpr(t, c.expr))
		checkTrue(t, ok, c.expr+" must parse")
		checkEqual(t, code, c.code)
		checkEqual(t, str, c.str)
	}

	// ellipsis comes from a func type parameter (not a standalone expr)
	ft := parseExpr(t, "func(...int)").(*ast.FuncType)
	code, str, ok := astgol.ExportParseExprCode(fx.O, ctx, fx.Fs, ft.Params.List[0].Type)
	checkTrue(t, ok, "...int must parse")
	checkEqual(t, code, audtps.EntryPrimitive)
	checkEqual(t, str, "...int")

	// stdlib selector resolves through the type checker import list
	code, str, ok = astgol.ExportParseExprCode(fx.O, ctx, fx.Fs, parseExpr(t, "ast.File"))
	checkTrue(t, ok, "ast.File must parse")
	checkEqual(t, code, audtps.EntryStruct)
	checkEqual(t, str, "ast.File")

	// nil expr and cancelled context
	if _, _, ok := astgol.ExportParseExprCode(fx.O, ctx, fx.Fs, nil); ok {
		t.Fatal("nil expr must fail")
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, ok := astgol.ExportParseExprCode(fx.O, cctx, fx.Fs, parseExpr(t, "int")); ok {
		t.Fatal("cancelled context must fail")
	}
}

// TestWBParseExprFromImports verifies that parseExprFromImports resolves only Goroot (stdlib) selectors.
func TestWBParseExprFromImports(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)

	// stdlib selector: classified through the Goroot import scope
	code, str, ok := astgol.ExportParseExprFromImports(fx.O, fx.Fs, parseExpr(t, "ast.File"))
	checkTrue(t, ok, "ast.File must resolve via imports")
	checkEqual(t, code, audtps.EntryStruct)
	checkEqual(t, str, "ast.File")

	// non-Goroot import: not handled here
	if _, _, ok := astgol.ExportParseExprFromImports(fx.O, fx.Fs, parseExpr(t, "y.T")); ok {
		t.Fatal("non-Goroot selector must not resolve via parseExprFromImports")
	}

	// non-selector expr
	if _, _, ok := astgol.ExportParseExprFromImports(fx.O, fx.Fs, parseExpr(t, "int")); ok {
		t.Fatal("non-selector must not resolve")
	}
}

// TestWBParseExprTypeFromExpr verifies type deduction from constant and call expressions through the type checker.
func TestWBParseExprTypeFromExpr(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)
	ctx := context.Background()

	cases := []struct {
		expr string
		code audtps.CodeType
		str  string
	}{
		{"1", audtps.EntryPrimitive, "int"},
		{"1.5", audtps.EntryPrimitive, "float64"},
		{`"s"`, audtps.EntryPrimitive, "string"},
		{"'c'", audtps.EntryPrimitive, "rune"},
		{"1i", audtps.EntryPrimitive, "complex128"},
		{"true", audtps.EntryPrimitive, "bool"},
		{"nil", audtps.EntryPrimitive, "any"},
		{"iota", audtps.EntryPrimitive, "int"},
		{"1+2", audtps.EntryPrimitive, "int"},
		{"-1", audtps.EntryPrimitive, "int"},
		{"(1)", audtps.EntryPrimitive, "int"},
		{"new(int)", audtps.EntryPrimitive, "*int"},
		{"make([]int)", audtps.EntryPrimitive, "[]int"},
		{"y.T", audtps.EntryCustom, "y.T"},
	}
	for _, c := range cases {
		code, str, ok := astgol.ExportParseExprTypeFromExpr(fx.O, ctx, fx.Fs, parseExpr(t, c.expr))
		checkTrue(t, ok, c.expr+" must deduce")
		checkEqual(t, code, c.code)
		checkEqual(t, str, c.str)
	}

	if _, _, ok := astgol.ExportParseExprTypeFromExpr(fx.O, ctx, fx.Fs, nil); ok {
		t.Fatal("nil expr must fail")
	}
}

// TestWBParseValueSpecType verifies value-spec type resolution: explicit, inherited from the previous spec, external selector, and nil spec.
func TestWBParseValueSpecType(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)
	ctx := context.Background()

	// explicit type
	vsC := findValueSpec(t, fx.Afs, "C")
	code, str, ok := astgol.ExportParseValueSpecType(fx.O, ctx, fx.Fs, fx.Afs, vsC)
	checkTrue(t, ok, "C must resolve")
	checkEqual(t, code, audtps.EntryPrimitive)
	checkEqual(t, str, "int")

	// inherited type from the preceding spec of the same block
	vsD := findValueSpec(t, fx.Afs, "D")
	tpe, _ := astgol.ExportGetInheritedValueSpec(fx.O, fx.Afs, vsD)
	if tpe == nil {
		t.Fatal("D must inherit a type from C")
	}
	code, str, ok = astgol.ExportParseValueSpecType(fx.O, ctx, fx.Fs, fx.Afs, vsD)
	checkTrue(t, ok, "D must resolve through inheritance")
	checkEqual(t, code, audtps.EntryPrimitive)
	checkEqual(t, str, "int")

	// var with an external type
	vsV := findValueSpec(t, fx.Afs, "V")
	code, str, ok = astgol.ExportParseValueSpecType(fx.O, ctx, fx.Fs, fx.Afs, vsV)
	checkTrue(t, ok, "V must resolve")
	checkEqual(t, code, audtps.EntryCustom)
	checkEqual(t, str, "y.T")

	// nil spec
	if _, _, ok := astgol.ExportParseValueSpecType(fx.O, ctx, fx.Fs, fx.Afs, nil); ok {
		t.Fatal("nil spec must fail")
	}
}

// TestWBIsTypeParam verifies that isTypeParam detects generic type parameters and rejects plain identifiers and nil files.
func TestWBIsTypeParam(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)

	checkTrue(t, astgol.ExportIsTypeParam(fx.O, fx.Afs, &ast.Ident{Name: "T"}), "T is a type param of g")
	checkTrue(t, !astgol.ExportIsTypeParam(fx.O, fx.Afs, &ast.Ident{Name: "S"}), "S is not a type param")
	checkTrue(t, !astgol.ExportIsTypeParam(fx.O, nil, &ast.Ident{Name: "T"}), "nil file must be false")
}

// TestWBGetParams verifies getParams on the fixture: the alias is kept in the type string (O2), the canonical package path is recorded (E2) and dependencies are collected.
func TestWBGetParams(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)
	ctx := context.Background()

	fn := findFunc(t, fx.Afs, "f")
	if fn.Type == nil || fn.Type.Params == nil || len(fn.Type.Params.List) != 2 {
		t.Fatal("f must have 2 params")
	}

	prm, dep, err := astgol.ExportGetParams(fx.O, ctx, fx.PLocal.GetID(), fx.Fs, fx.Afs, "f", fn.Type.Params.List[0])
	checkNoErr(t, err)
	checkEqual(t, len(prm), 1)
	p := prm[0]
	_, ts := p.GetType()
	checkEqual(t, ts, "y.T")                            // representation keeps the alias (O2)
	checkEqual(t, p.GetPackage(), "go.example.com/x/y") // canonical path (E2)
	checkTrue(t, len(dep) >= 1, "deps must be collected")

	prm, _, err = astgol.ExportGetParams(fx.O, ctx, fx.PLocal.GetID(), fx.Fs, fx.Afs, "f", fn.Type.Params.List[1])
	checkNoErr(t, err)
	_, ts = prm[0].GetType()
	checkEqual(t, ts, "ast.File")
	checkEqual(t, prm[0].GetPackage(), "go/ast")
}

// TestWBGetDepend verifies that getDepend resolves an external selector to the dependency entry and ignores local receivers.
func TestWBGetDepend(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)
	ctx := context.Background()

	// dbt.Println resolves to the Println entry of the dependency package
	sel := findSelector(t, fx.Afs, "y", "Println")
	ent := astgol.ExportGetDepend(fx.O, ctx, fx.Fs, fx.Afs, sel)
	if ent == nil || ent.IsEmpty() {
		t.Fatal("y.Println must resolve to an entry")
	}
	checkEqual(t, ent.GetName(), "Println")
	checkEqual(t, ent.GetPkgId(), fx.PDep.GetID())

	// a selector rooted at a local variable resolves to nothing external
	local := findSelector(t, fx.Afs, "s", "M")
	if ent := astgol.ExportGetDepend(fx.O, ctx, fx.Fs, fx.Afs, local); ent != nil {
		t.Fatalf("local selector must not resolve via getDepend, got %v", ent)
	}
}

// TestWBGetDependGoRootClassification (R24) verifies that the GoRoot
// classification returned by getPackage is propagated to its callers:
// getDepend consumes the flag to skip standard-library dependencies with an
// Info log (never an Error "Cannot find package for dependency"), while a
// package genuinely absent from the base keeps the Error with flag false.
func TestWBGetDependGoRootClassification(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)
	ctx := context.Background()

	rec := &recUxi{Manager: astgol.ExportGetUxi(fx.O)}
	astgol.ExportSetUxi(fx.O, rec)

	// stdlib selector ast.File: GoRoot skip, nil entry, Info only
	sel := findSelector(t, fx.Afs, "ast", "File")
	if ent := astgol.ExportGetDepend(fx.O, ctx, fx.Fs, fx.Afs, sel); ent != nil {
		t.Fatalf("GoRoot dependency must return nil, got %v", ent)
	}
	checkTrue(t, rec.hasInfo("Skip GoRoot dependencies"), "GoRoot skip must be logged at Info level")
	checkTrue(t, !rec.hasErr("Cannot find package for dependency"), "GoRoot skip must not log an Error")

	// registered dependency y.Println: resolves normally, no Error
	sel = findSelector(t, fx.Afs, "y", "Println")
	ent := astgol.ExportGetDepend(fx.O, ctx, fx.Fs, fx.Afs, sel)
	if ent == nil || ent.IsEmpty() {
		t.Fatal("y.Println must resolve to an entry")
	}
	checkEqual(t, ent.GetName(), "Println")
	checkTrue(t, !rec.hasErr("Cannot find package for dependency"), "resolved dependency must not log an Error")

	// contrast: a non-GoRoot path absent from the base reports (nil, false)
	// and keeps the Error
	p, isr := astgol.ExportGetPackage(fx.O, fx.Fs, "go.example.com/unknown")
	checkTrue(t, p == nil && !isr, "unknown package must be (nil, false)")
	checkTrue(t, rec.hasErr("Cannot find package for dependency"), "missing package must log an Error")

	// getPackage contract on the GoRoot classification itself
	for _, pth := range []string{"builtin", "fmt", "go/ast"} {
		p, isr := astgol.ExportGetPackage(fx.O, fx.Fs, pth)
		checkTrue(t, p == nil && isr, "stdlib path "+pth+" must be (nil, true)")
	}
	p, isr = astgol.ExportGetPackage(fx.O, fx.Fs, "go.example.com/x/y")
	checkTrue(t, !isr && p != nil && p.GetID() == fx.PDep.GetID(), "registered dep must be (pkg, false)")
}

// TestWBGetTypeDepend verifies getTypeDepend for external selectors, local identifiers and primitives (nil entries only).
func TestWBGetTypeDepend(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)
	ctx := context.Background()

	// external selector -> dependency entry T
	deps := astgol.ExportGetTypeDepend(fx.O, ctx, fx.Fs, fx.Afs, fx.PLocal.GetID(), parseExpr(t, "y.T"))
	checkTrue(t, len(deps) == 1 && deps[0] != nil && deps[0].GetName() == "T", "dbt.T must depend on T")

	// local ident -> local entry S
	deps = astgol.ExportGetTypeDepend(fx.O, ctx, fx.Fs, fx.Afs, fx.PLocal.GetID(), parseExpr(t, "S"))
	checkTrue(t, len(deps) == 1 && deps[0] != nil && deps[0].GetName() == "S", "S must depend on local S")

	// primitive -> only nil entries (getLocTypeDepend skips primitives)
	deps = astgol.ExportGetTypeDepend(fx.O, ctx, fx.Fs, fx.Afs, fx.PLocal.GetID(), parseExpr(t, "int"))
	for _, d := range deps {
		if d != nil {
			t.Fatalf("int must have no dependency, got %v", d)
		}
	}
}

// TestWBGetLocDepend verifies getLocDepend for local calls, builtins (skipped) and nil expressions.
func TestWBGetLocDepend(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)
	ctx := context.Background()

	// call of a local function resolves to its entry
	ent := astgol.ExportGetLocDepend(fx.O, ctx, fx.Fs, fx.PLocal.GetID(), parseExpr(t, "f()"))
	if ent == nil || ent.GetName() != "f" {
		t.Fatalf("f() must resolve to entry f, got %v", ent)
	}

	// builtins are skipped
	if ent := astgol.ExportGetLocDepend(fx.O, ctx, fx.Fs, fx.PLocal.GetID(), parseExpr(t, "len(\"x\")")); ent != nil {
		t.Fatalf("builtin len must be skipped, got %v", ent)
	}

	// nil expr
	if ent := astgol.ExportGetLocDepend(fx.O, ctx, fx.Fs, fx.PLocal.GetID(), nil); ent != nil {
		t.Fatalf("nil must return nil, got %v", ent)
	}
}

// TestWBGetMethodValueEntry verifies method-value resolution through the type checker Selections map and the unknown-file path.
func TestWBGetMethodValueEntry(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)

	// s.M() resolves through the Selections map to the local M entry
	sel := findSelector(t, fx.Afs, "s", "M")
	ent := astgol.ExportGetMethodValueEntry(fx.O, fx.Fs, sel)
	if ent == nil || ent.IsEmpty() {
		t.Fatal("s.M must resolve to an entry")
	}
	checkEqual(t, ent.GetName(), "M")

	// unknown file
	if ent := astgol.ExportGetMethodValueEntry(fx.O, "/nope.go", sel); ent != nil {
		t.Fatalf("unknown file must return nil, got %v", ent)
	}
}

// TestWBParseGoMod verifies parseGoMod extraction of the module path and require blocks, including single requires and comments.
func TestWBParseGoMod(t *testing.T) {
	o := astgol.ExportNewMdl(nil, nil)

	name, deps := astgol.ExportParseGoMod(o, []byte(`module go.example.com/m

go 1.21

require (
	go.example.com/x v0.0.0
	// a comment
	github.com/other/y v1.2.3
)

require go.example.com/z v2.0.0
`))
	checkEqual(t, name, "go.example.com/m")
	checkTrue(t, len(deps) >= 3, "deps must include the require blocks")

	name, _ = astgol.ExportParseGoMod(o, []byte("// no module here\n"))
	checkEqual(t, name, "")
}

// TestWBGetTypeDependBranches verifies getTypeDepend on func, struct, map, index and binary expressions, plus the nil expression.
func TestWBGetTypeDependBranches(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)
	ctx := context.Background()
	pki := fx.PLocal.GetID()

	// func type: deps carried by params and results
	deps := astgol.ExportGetTypeDepend(fx.O, ctx, fx.Fs, fx.Afs, pki, parseExpr(t, "func(y.T) (S, error)"))
	names := depNames(deps)
	checkTrue(t, containsStr(names, "T"), "func type must carry dep T")
	checkTrue(t, containsStr(names, "S"), "func type must carry dep S")

	// struct type: deps carried by fields
	deps = astgol.ExportGetTypeDepend(fx.O, ctx, fx.Fs, fx.Afs, pki, parseExpr(t, "struct{ A y.T; B int }"))
	names = depNames(deps)
	checkTrue(t, containsStr(names, "T"), "struct type must carry dep T")

	// map type: key and value
	deps = astgol.ExportGetTypeDepend(fx.O, ctx, fx.Fs, fx.Afs, pki, parseExpr(t, "map[string]y.T"))
	names = depNames(deps)
	checkTrue(t, containsStr(names, "T"), "map value must carry dep T")

	// index expr: base + index
	deps = astgol.ExportGetTypeDepend(fx.O, ctx, fx.Fs, fx.Afs, pki, parseExpr(t, "S[int]"))
	names = depNames(deps)
	checkTrue(t, containsStr(names, "S"), "generic base must carry dep S")

	// binary expr: both operands
	deps = astgol.ExportGetTypeDepend(fx.O, ctx, fx.Fs, fx.Afs, pki, parseExpr(t, "1 + 2"))
	checkTrue(t, deps != nil, "binary expr returns a slice")

	// nil expr
	if deps := astgol.ExportGetTypeDepend(fx.O, ctx, fx.Fs, fx.Afs, pki, nil); deps != nil {
		t.Fatalf("nil expr must return nil, got %v", deps)
	}
}

// TestWBParseFile verifies that the set pass (parseFile) registers an entry for every declaration of the fixture file.
func TestWBParseFile(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)
	ctx := context.Background()

	// parseFile walks every declaration of the fixture file and registers
	// entries through the handlers (set pass)
	checkNoErr(t, astgol.ExportParseFile(fx.O, ctx, fx.PLocal.GetID(), fx.Fs, fx.Afs))

	// entries for the declarations must now exist in the manager
	found := map[string]bool{}
	fx.Mgr.EntWalk(func(e audent.Entry) bool {
		found[e.GetName()] = true
		return true
	})
	for _, want := range []string{"S", "C", "D", "V", "f", "g", "main", "M", "Exported"} {
		checkTrue(t, found[want], "entry "+want+" must be registered by parseFile")
	}
}

// TestWBIsExportedNode verifies isExportedNode on lowercase funcs, exported types and nil nodes.
func TestWBIsExportedNode(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)
	// lowercase func is not exported
	fn := findFunc(t, fx.Afs, "f")
	checkTrue(t, !astgol.ExportIsExportedNode(fn), "lowercase f must not be exported")
	// exported type S is
	var ts *ast.TypeSpec
	ast.Inspect(fx.Afs, func(n ast.Node) bool {
		if v, ok := n.(*ast.TypeSpec); ok && v.Name.Name == "S" {
			ts = v
			return false
		}
		return true
	})
	checkTrue(t, astgol.ExportIsExportedNode(ts), "exported type S must be detected")
	checkTrue(t, !astgol.ExportIsExportedNode(nil), "nil node must be false")
}

// TestWBNormalizeTypeSpecCode verifies normalizeTypeSpecCode: struct specs unchanged, func-based specs normalized to EntryCustom, nil spec unchanged.
func TestWBNormalizeTypeSpecCode(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)
	// a TypeSpec based on an imported type normalizes from EntryNone
	var ts *ast.TypeSpec
	ast.Inspect(fx.Afs, func(n ast.Node) bool {
		if v, ok := n.(*ast.TypeSpec); ok && v.Name.Name == "S" {
			ts = v
			return false
		}
		return true
	})
	if ts == nil {
		t.Fatal("type S not found")
	}
	// struct type: nothing to normalize, the code is returned as is
	got := astgol.ExportNormalizeTypeSpecCode(fx.O, audtps.EntryNone, ts)
	checkEqual(t, got, audtps.EntryNone)

	// func-based type spec: EntryFunction normalizes to EntryCustom
	h := &ast.TypeSpec{Name: &ast.Ident{Name: "H"}, Type: parseExpr(t, "func()")}
	got = astgol.ExportNormalizeTypeSpecCode(fx.O, audtps.EntryFunction, h)
	checkEqual(t, got, audtps.EntryCustom)

	// nil spec: returned unchanged
	checkEqual(t, astgol.ExportNormalizeTypeSpecCode(fx.O, audtps.EntryPrimitive, nil), audtps.EntryPrimitive)
}

// TestWBCloseClearsASTCache is a regression test for D62: Close must release
// the AST cache, so listAST must be empty afterwards.
func TestWBCloseClearsASTCache(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)
	checkTrue(t, len(astgol.ExportListAST(fx.O)) == 2, "both fixture files must be cached before Close")

	checkNoErr(t, fx.O.Close())
	checkTrue(t, len(astgol.ExportListAST(fx.O)) == 0, "Close must clear the AST cache")
}

// TestWBGetLocDependBranches verifies getLocDepend branches: composite lit, pointer, unary (unhandled), selector, unknown name and variable ident.
func TestWBGetLocDependBranches(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)
	ctx := context.Background()
	pki := fx.PLocal.GetID()

	// composite literal of a local type
	if ent := astgol.ExportGetLocDepend(fx.O, ctx, fx.Fs, pki, parseExpr(t, "S{}")); ent == nil || ent.GetName() != "S" {
		t.Fatalf("S{} must resolve to S, got %v", ent)
	}
	// pointer type expression (StarExpr) recurses to the base
	if ent := astgol.ExportGetLocDepend(fx.O, ctx, fx.Fs, pki, parseExpr(t, "*S")); ent == nil || ent.GetName() != "S" {
		t.Fatalf("*S must resolve to S, got %v", ent)
	}
	// unary & is not handled by getLocDepend
	if ent := astgol.ExportGetLocDepend(fx.O, ctx, fx.Fs, pki, parseExpr(t, "&S{}")); ent != nil {
		t.Fatalf("&S{} must not resolve, got %v", ent)
	}
	// selector on a receiver: method name resolved as local entry
	if ent := astgol.ExportGetLocDepend(fx.O, ctx, fx.Fs, pki, parseExpr(t, "s.M")); ent == nil || ent.GetName() != "M" {
		t.Fatalf("s.M must resolve to M, got %v", ent)
	}
	// unknown local name
	if ent := astgol.ExportGetLocDepend(fx.O, ctx, fx.Fs, pki, parseExpr(t, "Unknown()")); ent != nil {
		t.Fatalf("unknown must be nil, got %v", ent)
	}
	// ident that is a variable is skipped: craft one via the fixture (s in main)
	var sIdent *ast.Ident
	ast.Inspect(fx.Afs, func(n ast.Node) bool {
		if as, ok := n.(*ast.AssignStmt); ok {
			if idt, ok := as.Lhs[0].(*ast.Ident); ok && idt.Name == "s" {
				sIdent = idt
				return false
			}
		}
		return true
	})
	if sIdent == nil {
		t.Fatal("var s not found")
	}
	if ent := astgol.ExportGetLocDepend(fx.O, ctx, fx.Fs, pki, sIdent); ent != nil {
		t.Fatalf("variable ident must be skipped, got %v", ent)
	}
}

// TestWBIsExportedNodeBranches verifies isExportedNode on exported funcs, documented const blocks and unexported value specs.
func TestWBIsExportedNodeBranches(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)

	// exported func
	fn := findFunc(t, fx.Afs, "Exported")
	checkTrue(t, astgol.ExportIsExportedNode(fn), "Exported must be exported")

	// GenDecl const block with exported names and a doc comment
	var gd *ast.GenDecl
	ast.Inspect(fx.Afs, func(n ast.Node) bool {
		if g, ok := n.(*ast.GenDecl); ok && g.Tok.String() == "const" {
			gd = g
			return false
		}
		return true
	})
	if gd == nil {
		t.Fatal("const block not found")
	}
	checkTrue(t, astgol.ExportIsExportedNode(gd), "const block with C/D must be exported")

	// unexported valuespec
	vs := findValueSpec(t, fx.Afs, "C")
	_ = vs
	unexported := &ast.ValueSpec{Names: []*ast.Ident{{Name: "low"}}}
	checkTrue(t, !astgol.ExportIsExportedNode(unexported), "lowercase valuespec must not be exported")
}

// TestWBGetPositionNil verifies that getPosition returns (-1, -1) on nil inputs.
func TestWBGetPositionNil(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)
	l, c := astgol.ExportGetPosition(fx.O, nil, nil)
	checkEqual(t, l, -1)
	checkEqual(t, c, -1)
}

// TestWBGetParamsFuncTypeAndError verifies getParams on a nested func type (nested params land in inputs) and the error path for unclassifiable params.
func TestWBGetParamsFuncTypeAndError(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)
	ctx := context.Background()

	// field of func type: nested params land in sin/sou
	ft := parseExpr(t, "func(h func(y.T) S)").(*ast.FuncType)
	fld := ft.Params.List[0]
	prm, _, err := astgol.ExportGetParams(fx.O, ctx, fx.PLocal.GetID(), fx.Fs, fx.Afs, "wrap", fld)
	checkNoErr(t, err)
	p := prm[0]
	checkEqual(t, p.GetTypeCode(), audtps.EntryFunction)
	inp := p.GetInput()
	checkTrue(t, len(inp) == 1, "nested func param must appear in inputs")
	// note: the expr was parsed outside the fixture file, so its idents are
	// not in TypesInfo.Uses and GetPackage stays empty here; the canonical
	// package attribution is covered by TestWBGetParams on real AST nodes
	_, its := inp[0].GetType()
	checkEqual(t, its, "y.T")

	// invalid params: unclassifiable type and no deps -> error
	bad := &ast.Field{Type: parseExpr(t, "1+2")}
	if _, _, err := astgol.ExportGetParams(fx.O, ctx, fx.PLocal.GetID(), fx.Fs, fx.Afs, "bad", bad); err == nil {
		t.Fatal("invalid params must return an error")
	}
}

// TestWBUpdClearsOutdated locks the status zone of the update pass (audit
// B33): after an upd* handler runs on an entry, the Outdated bit must be
// cleared on the stored entry.
func TestWBUpdClearsOutdated(t *testing.T) {
	fx := astgol.ExportLoadWBFixture(t)
	ctx := context.Background()

	// set pass: register the entries of the fixture file
	checkNoErr(t, astgol.ExportParseFile(fx.O, ctx, fx.PLocal.GetID(), fx.Fs, fx.Afs))

	var ent audent.Entry
	fx.Mgr.EntWalk(func(e audent.Entry) bool {
		if e.GetName() == "f" {
			ent = e
			return false
		}
		return true
	})
	if ent == nil {
		t.Fatal("entry f not registered by the set pass")
	}

	// mark the entry Outdated, as a stale target referenced by a Step4 worker
	ent.SetStatusOutdated()
	fx.Mgr.EntAdd(ent)
	checkTrue(t, fx.Mgr.EntGet(ent.GetID()).IsStatusOutdated(), "entry must be Outdated before the update pass")

	// update pass on the same FuncDecl
	fn := findFunc(t, fx.Afs, "f")
	astgol.ExportProcessNode(fx.O, ctx, fx.PLocal.GetID(), fx.Fs, fx.Afs, fn, true)

	checkTrue(t, !fx.Mgr.EntGet(ent.GetID()).IsStatusOutdated(), "upd* must clear the Outdated bit on the updated entry")
}

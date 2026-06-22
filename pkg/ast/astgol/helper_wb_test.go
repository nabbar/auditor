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

package astgol

import (
	"context"
	"go/ast"
	"go/parser"
	"os"
	"path/filepath"
	"testing"

	audent "github.com/nabbar/auditor/pkg/data/entry"
	auddbm "github.com/nabbar/auditor/pkg/data/manager"
	audpkg "github.com/nabbar/auditor/pkg/data/pkg"
	audtps "github.com/nabbar/auditor/pkg/data/types"
	auduxi "github.com/nabbar/auditor/pkg/uxi"
	logcfg "github.com/nabbar/golib/logger/config"
	loglvl "github.com/nabbar/golib/logger/level"
	astgop "golang.org/x/tools/go/packages"
)

// wbCheck helpers (local to the white-box test package clause).

// wbNoErr fails the test when err is not nil.
func wbNoErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// wbEqual fails the test when got != want.
func wbEqual[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// wbTrue fails the test when cond is false.
func wbTrue(t *testing.T, cond bool, msg string) {
	t.Helper()
	if !cond {
		t.Fatalf("expected true: %s", msg)
	}
}

// wbParseExpr parses a Go expression for the tests.
func wbParseExpr(t *testing.T, s string) ast.Expr {
	t.Helper()
	e, err := parser.ParseExpr(s)
	wbNoErr(t, err)
	return e
}

// wbFindFunc returns the FuncDecl with the given name in the fixture file.
func wbFindFunc(t *testing.T, afs *ast.File, name string) *ast.FuncDecl {
	t.Helper()
	for _, d := range afs.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Name.Name == name {
			return fn
		}
	}
	t.Fatalf("func %s not found", name)
	return nil
}

// wbFindValueSpec returns the ValueSpec with the given name.
func wbFindValueSpec(t *testing.T, afs *ast.File, name string) *ast.ValueSpec {
	t.Helper()
	var found *ast.ValueSpec
	ast.Inspect(afs, func(n ast.Node) bool {
		if vs, ok := n.(*ast.ValueSpec); ok {
			for _, nm := range vs.Names {
				if nm.Name == name {
					found = vs
					return false
				}
			}
		}
		return true
	})
	if found == nil {
		t.Fatalf("valuespec %s not found", name)
	}
	return found
}

// wbFindSelector walks the fixture file and returns the first SelectorExpr
// whose root ident has the given name and whose Sel is selName.
func wbFindSelector(t *testing.T, afs *ast.File, root, selName string) *ast.SelectorExpr {
	t.Helper()
	var found *ast.SelectorExpr
	ast.Inspect(afs, func(n ast.Node) bool {
		if found != nil {
			return false
		}
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == selName {
			if idt, ok := sel.X.(*ast.Ident); ok && idt.Name == root {
				found = sel
				return false
			}
		}
		return true
	})
	if found == nil {
		t.Fatalf("selector %s.%s not found", root, selName)
	}
	return found
}

// o2s renders an expr back to source-ish text for comparison.
func o2s(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.SelectorExpr:
		return o2s(t.X) + "." + t.Sel.Name
	default:
		return ""
	}
}

// wbDepNames extracts the entry names from a dependency slice.
func wbDepNames(deps []audent.Entry) []string {
	var names []string
	for _, d := range deps {
		if d != nil {
			names = append(names, d.GetName())
		}
	}
	return names
}

// containsStr reports whether the slice contains the given string.
func containsStr(l []string, s string) bool {
	for _, v := range l {
		if v == s {
			return true
		}
	}
	return false
}

// ---- fixture loader ----

// wbFixture holds a test module loaded through go/packages plus the mdl
// under test and the manager pre-populated with the fixture's module,
// packages and entries.
type wbFixture struct {
	dir      string
	fs       string // absolute path of main.go
	afs      *ast.File
	aliasFs  string // absolute path of alias.go
	aliasAfs *ast.File
	colFs    string // absolute path of collision.go (E2 alias-collision fixture)
	colAfs   *ast.File
	lpkg     *astgop.Package
	o        *mdl
	mgr      auddbm.Manager
	pLocal   audpkg.Package
	pDep     audpkg.Package
}

// wbFile is an extra fixture file (path relative to the module dir, content).
type wbFile struct {
	rel     string
	content string
}

// wbWrite writes a fixture file, creating parent directories as needed.
func wbWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// loadWBFixture builds the fixture module in a temp dir, registers its
// module/packages/entries in a manager, loads it with go/packages and caches
// the ASTs in a fresh *mdl. Extra files (relative to the module dir) may be
// added, for example the E2 alias-collision fixture (collision.go + x/al).
func loadWBFixture(t *testing.T, extra ...wbFile) *wbFixture {
	t.Helper()

	dir := t.TempDir()
	wbWrite(t, filepath.Join(dir, "go.mod"), `module go.example.com/m

go 1.21

require go.example.com/x v0.0.0

replace go.example.com/x => ./x
`)
	wbWrite(t, filepath.Join(dir, "main.go"), fixtureMainWB)
	wbWrite(t, filepath.Join(dir, "alias.go"), fixtureAliasWB)
	wbWrite(t, filepath.Join(dir, "x", "go.mod"), `module go.example.com/x

go 1.21
`)
	wbWrite(t, filepath.Join(dir, "x", "y", "y.go"), `package y

type T struct{ V int }

func Println() {}
`)
	for _, f := range extra {
		wbWrite(t, filepath.Join(dir, f.rel), f.content)
	}

	u, err := auduxi.New(context.Background(), logcfg.Options{
		Stdout: &logcfg.OptionsStd{
			DisableStandard:  true,
			DisableStack:     true,
			DisableTimestamp: true,
			EnableTrace:      false,
			DisableColor:     true,
			EnableAccessLog:  false,
		},
	}, loglvl.NilLevel, false, 1)
	if err != nil {
		t.Fatal(err)
	}

	mgr, lnk := auddbm.New(u)
	audpkg.RegisterGetModule(lnk.ModGet)
	audent.RegisterGetPackage(lnk.PkgGet)
	audent.RegisterGetEntry(lnk.EntGet)

	m := mgr.ModNew("go.example.com/m", filepath.Join(dir, "go.mod"))
	if m == nil {
		t.Fatal("nil local module")
	}
	mgr.ModAdd(m)
	dep := mgr.ModNew("go.example.com/x", "")
	if dep == nil {
		t.Fatal("nil dep module")
	}
	mgr.ModAdd(dep)

	pLocal := mgr.PkgNewOrMerge(m.GetID(), "go.example.com/m/main.go")
	if pLocal == nil {
		t.Fatal("nil local package")
	}
	pDep := mgr.PkgNewOrMerge(dep.GetID(), "go.example.com/x/y/y.go")
	if pDep == nil {
		t.Fatal("nil dep package")
	}

	// entries used by getDepend / getMethodValueEntry / getLocTypeDepend
	for _, e := range []struct {
		pkg  audpkg.Package
		name string
		typ  string
		code audtps.CodeType
	}{
		{pDep, "T", "struct{}", audtps.EntryStruct},
		{pDep, "Println", "func()", audtps.EntryFunction},
		{pLocal, "S", "struct{}", audtps.EntryStruct},
		{pLocal, "M", "func()", audtps.EntryFunction},
		{pLocal, "f", "func()", audtps.EntryFunction},
	} {
		if ent := mgr.EntNewOrMerge(e.pkg.GetID(), e.name, e.typ, e.code, "go", nil); ent == nil {
			t.Fatalf("nil entry %s", e.name)
		}
	}

	cfg := &astgop.Config{
		Mode: astgop.NeedName | astgop.NeedFiles | astgop.NeedSyntax | astgop.NeedTypes |
			astgop.NeedTypesInfo | astgop.NeedImports | astgop.NeedDeps | astgop.NeedModule,
		Dir: dir,
	}
	pkgs, err := astgop.Load(cfg, ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) != 1 || len(pkgs[0].Syntax) == 0 {
		t.Fatalf("unexpected load result: %d packages", len(pkgs))
	}

	o := ExportNewMdl(u, lnk)
	lpkg := pkgs[0]
	fx := &wbFixture{
		dir:    dir,
		lpkg:   lpkg,
		o:      o,
		mgr:    mgr,
		pLocal: pLocal,
		pDep:   pDep,
	}
	for i, gf := range lpkg.GoFiles {
		o.addAST(gf, pLocal.GetID(), lpkg.Syntax[i], lpkg)
		if filepath.Base(gf) == "main.go" {
			fx.fs = gf
			fx.afs = lpkg.Syntax[i]
		}
		if filepath.Base(gf) == "alias.go" {
			fx.aliasFs = gf
			fx.aliasAfs = lpkg.Syntax[i]
		}
		if filepath.Base(gf) == "collision.go" {
			fx.colFs = gf
			fx.colAfs = lpkg.Syntax[i]
		}
	}
	if fx.fs == "" || fx.aliasFs == "" {
		t.Fatal("fixture files main.go/alias.go not loaded")
	}
	return fx
}

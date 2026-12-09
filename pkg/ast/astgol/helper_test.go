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
	"fmt"
	"go/ast"
	"go/parser"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	astgol "github.com/nabbar/auditor/pkg/ast/astgol"
	astgen "github.com/nabbar/auditor/pkg/ast/generic"
	audent "github.com/nabbar/auditor/pkg/data/entry"
	auddbm "github.com/nabbar/auditor/pkg/data/manager"
	audpkg "github.com/nabbar/auditor/pkg/data/pkg"
	audtps "github.com/nabbar/auditor/pkg/data/types"
	auduxi "github.com/nabbar/auditor/pkg/uxi"
	liblog "github.com/nabbar/golib/logger"
	logcfg "github.com/nabbar/golib/logger/config"
	loglvl "github.com/nabbar/golib/logger/level"
	semtps "github.com/nabbar/golib/semaphore/types"
	spfcbr "github.com/spf13/cobra"
)

// checkNoErr fails the test when err is not nil.
func checkNoErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// checkErr fails the test when err is nil.
func checkErr(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
}

// checkEqual fails the test when got != want.
func checkEqual[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// checkTrue fails the test when cond is false.
func checkTrue(t *testing.T, cond bool, msg string) {
	t.Helper()
	if !cond {
		t.Fatalf("expected true: %s", msg)
	}
}

// checkNil fails the test when v is not nil.
func checkNil(t *testing.T, v any) {
	t.Helper()
	if v != nil {
		t.Fatalf("expected nil, got %#v", v)
	}
}

// checkNotNil fails the test when v is nil.
func checkNotNil(t *testing.T, v any) {
	t.Helper()
	if v == nil {
		t.Fatal("expected non-nil value")
	}
}

// mockUxi is a no-op implementation of auduxi.Manager.
type mockUxi struct {
	ctx context.Context
}

var _ auduxi.Manager = (*mockUxi)(nil)

func newMockUxi() *mockUxi { return &mockUxi{ctx: context.Background()} }

func (m *mockUxi) Close() error                                           { return nil }
func (m *mockUxi) Deadline() (time.Time, bool)                            { return m.ctx.Deadline() }
func (m *mockUxi) Done() <-chan struct{}                                  { return m.ctx.Done() }
func (m *mockUxi) Err() error                                             { return m.ctx.Err() }
func (m *mockUxi) Value(key any) any                                      { return m.ctx.Value(key) }
func (m *mockUxi) Info(format string, args ...interface{})                {}
func (m *mockUxi) InfoData(format string, data any, args ...any)          {}
func (m *mockUxi) Warning(format string, args ...interface{})             {}
func (m *mockUxi) WarningData(format string, data any, args ...any)       {}
func (m *mockUxi) Error(format string, args ...interface{})               {}
func (m *mockUxi) ErrorData(format string, data any, args ...any)         {}
func (m *mockUxi) ErrorStack(message string, errs ...error)               {}
func (m *mockUxi) ErrorStackData(message string, data any, errs ...error) {}
func (m *mockUxi) Fatal(format string, args ...interface{})               {}
func (m *mockUxi) FatalStack(message string, errs ...error)               {}
func (m *mockUxi) NewBar(taskName string, totalItems int) semtps.SemBar {
	return nil
}
func (m *mockUxi) NewDropBar(taskName string, totalItems int) semtps.SemBar {
	return nil
}
func (m *mockUxi) FinishBar(...semtps.SemBar) {}
func (m *mockUxi) Logger() liblog.Logger      { return nil }

// writeFile writes content to path, creating parent directories.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeFixtureModule creates a Go module in dir with a local replaced
// dependency go.example.com/x exposing package y with type T.
func writeFixtureModule(t *testing.T, dir string) string {
	t.Helper()

	writeFile(t, filepath.Join(dir, "go.mod"), `module go.example.com/m

go 1.21

require go.example.com/x v0.0.0

replace go.example.com/x => ./x
`)
	writeFile(t, filepath.Join(dir, "main.go"), fixtureMain)
	writeFile(t, filepath.Join(dir, "alias.go"), fixtureAlias)
	writeFile(t, filepath.Join(dir, "x", "go.mod"), `module go.example.com/x

go 1.21
`)
	writeFile(t, filepath.Join(dir, "x", "y", "y.go"), `package y

type T struct{ V int }

func Println() {}
`)

	return filepath.Join(dir, "go.mod")
}

// enableGoFlag applies the default flag values (lang-go=true) as the real
// CLI does through AddFlags: the package-level flag vars are false until
// the flag set is parsed.
func enableGoFlag(t *testing.T) {
	t.Helper()
	cmd := &spfcbr.Command{}
	astgol.AddFlags(cmd)
	checkNoErr(t, cmd.PersistentFlags().Parse([]string{}))
}

// newTestManager builds a manager backed by the mock UXI.
func newTestManager(t *testing.T) (auddbm.Manager, *auddbm.Linker) {
	t.Helper()
	mgr, lnk := auddbm.New(newMockUxi())
	checkNotNil(t, mgr)
	checkNotNil(t, lnk)
	return mgr, lnk
}

// newRealUxi builds a real UXI manager with all output disabled: the pipeline
// needs functional (no-op) progress bars, which the mock does not provide.
func newRealUxi(t *testing.T) auduxi.Manager {
	t.Helper()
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
	checkNoErr(t, err)
	checkNotNil(t, u)
	return u
}

// newTestAST builds an astgol AST instance over the fixture module.
func newTestAST(t *testing.T, goModPath string) (astgen.AST, auddbm.Manager, *auddbm.Linker) {
	t.Helper()
	mgr, lnk := auddbm.New(newRealUxi(t))
	checkNotNil(t, mgr)
	checkNotNil(t, lnk)
	// the app bootstrap (pkg/common.go) wires the data getters to the linker;
	// the tests must do the same for pkg.New/entry.New to resolve
	audpkg.RegisterGetModule(lnk.ModGet)
	audent.RegisterGetPackage(lnk.PkgGet)
	audent.RegisterGetEntry(lnk.EntGet)
	a, err := astgol.GetAST(newRealUxi(t), lnk, goModPath)
	checkNoErr(t, err)
	checkNotNil(t, a)
	return a, mgr, lnk
}

// writeRegressionModuleBad creates a minimal Go module with the bad-param
// regression fixture and returns the path of its go.mod.
func writeRegressionModuleBad(t *testing.T, dir string) string {
	t.Helper()
	writeFile(t, filepath.Join(dir, "go.mod"), `module go.example.com/regressionbad

go 1.21
`)
	writeFile(t, filepath.Join(dir, "main.go"), fixtureRegressionBad)
	return filepath.Join(dir, "go.mod")
}

// writeRegressionModule creates a minimal Go module with the regression
// fixture and returns the path of its go.mod.
func writeRegressionModule(t *testing.T, dir string) string {
	t.Helper()
	writeFile(t, filepath.Join(dir, "go.mod"), `module go.example.com/regression

go 1.21
`)
	writeFile(t, filepath.Join(dir, "main.go"), fixtureRegression)
	return filepath.Join(dir, "go.mod")
}

// findEntry walks the manager and returns the entry with the given name.
func findEntry(t *testing.T, mgr interface {
	EntWalk(func(audent.Entry) bool)
}, name string) audent.Entry {
	t.Helper()
	var found audent.Entry
	mgr.EntWalk(func(e audent.Entry) bool {
		if e.GetName() == name {
			found = e
			return false
		}
		return true
	})
	if found == nil {
		t.Fatalf("entry %s not found after pipeline", name)
	}
	return found
}

// recUxi wraps a auduxi.Manager and records Error/ErrorStack/Info messages so
// tests can assert the log classification and the B40 skip behavior.
type recUxi struct {
	auduxi.Manager
	mu    sync.Mutex
	errs  []string
	infos []string
}

func (r *recUxi) Error(format string, args ...interface{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.errs = append(r.errs, fmt.Sprintf(format, args...))
}

func (r *recUxi) ErrorStack(message string, errs ...error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.errs = append(r.errs, message)
}

func (r *recUxi) Info(format string, args ...interface{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.infos = append(r.infos, fmt.Sprintf(format, args...))
}

func (r *recUxi) hasErr(sub string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.errs {
		if strings.Contains(e, sub) {
			return true
		}
	}
	return false
}

func (r *recUxi) hasInfo(sub string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.infos {
		if strings.Contains(e, sub) {
			return true
		}
	}
	return false
}

func (r *recUxi) countErr() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.errs)
}

func (r *recUxi) countInfo(sub string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	var n int
	for _, e := range r.infos {
		if strings.Contains(e, sub) {
			n++
		}
	}
	return n
}

// lookupEntry returns the entry with the given name, or nil if absent.
func lookupEntry(mgr auddbm.Manager, name string) audent.Entry {
	var found audent.Entry
	mgr.EntWalk(func(e audent.Entry) bool {
		if e.GetName() == name {
			found = e
			return false
		}
		return true
	})
	return found
}

// checkVarEntry asserts that an entry exists, is a variable and carries the
// exact type string.
func checkVarEntry(t *testing.T, mgr auddbm.Manager, name, typ string) {
	t.Helper()
	ent := lookupEntry(mgr, name)
	if ent == nil || ent.IsEmpty() {
		t.Fatalf("entry %s must be created", name)
	}
	c, s := ent.GetType()
	checkEqual(t, c, audtps.EntryVariable)
	checkEqual(t, s, typ)
}

// parseExpr parses a Go expression for the tests.
func parseExpr(t *testing.T, s string) ast.Expr {
	t.Helper()
	e, err := parser.ParseExpr(s)
	checkNoErr(t, err)
	return e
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

// findFunc returns the FuncDecl with the given name in the fixture file.
func findFunc(t *testing.T, afs *ast.File, name string) *ast.FuncDecl {
	t.Helper()
	for _, d := range afs.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Name.Name == name {
			return fn
		}
	}
	t.Fatalf("func %s not found", name)
	return nil
}

// findValueSpec returns the ValueSpec declaring the given name.
func findValueSpec(t *testing.T, afs *ast.File, name string) *ast.ValueSpec {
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

// findSelector walks the fixture file and returns the first SelectorExpr
// whose root ident has the given name and whose Sel is selName.
func findSelector(t *testing.T, afs *ast.File, root, selName string) *ast.SelectorExpr {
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

// depNames extracts the entry names from a dependency slice.
func depNames(deps []audent.Entry) []string {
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

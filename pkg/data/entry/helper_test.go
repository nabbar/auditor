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

package entry_test

import (
	"context"
	"sync"
	"testing"
	"time"

	audent "github.com/nabbar/auditor/pkg/data/entry"
	audids "github.com/nabbar/auditor/pkg/data/id"
	audmod "github.com/nabbar/auditor/pkg/data/mod"
	audpkg "github.com/nabbar/auditor/pkg/data/pkg"
	audtps "github.com/nabbar/auditor/pkg/data/types"
	auduxi "github.com/nabbar/auditor/pkg/uxi"
	liblog "github.com/nabbar/golib/logger"
	semtps "github.com/nabbar/golib/semaphore/types"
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

// mockUxi is a no-op implementation of auduxi.Manager used by the tests
// (entry.GetDependTreeUI, manager.New).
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
func (m *mockUxi) NewBar(taskName string, totalItems int) semtps.SemBar   { return nil }
func (m *mockUxi) NewDropBar(taskName string, totalItems int) semtps.SemBar {
	return nil
}
func (m *mockUxi) FinishBar(...semtps.SemBar) {}
func (m *mockUxi) Logger() liblog.Logger      { return nil }

// fixture registries: entry.New and entry.GetPkg resolve their package through
// the package-level registered getters, so the tests wire them to these maps.
var (
	fixtureMx   sync.Mutex
	fixtureOnce sync.Once
	fixtureMods = make(map[audids.ID]audmod.Module)
	fixturePkgs = make(map[audids.ID]audpkg.Package)
	fixtureEnts = make(map[audids.ID]audent.Entry)
)

// setupFixture wires the registered getters once, then builds and registers a
// module + package pair used as the parent of the tested entries.
func setupFixture(t *testing.T) (audmod.Module, audpkg.Package) {
	t.Helper()

	fixtureOnce.Do(func() {
		audpkg.RegisterGetModule(func(id audids.ID) audmod.Module {
			fixtureMx.Lock()
			defer fixtureMx.Unlock()
			return fixtureMods[id]
		})
		audent.RegisterGetPackage(func(id audids.ID) audpkg.Package {
			fixtureMx.Lock()
			defer fixtureMx.Unlock()
			return fixturePkgs[id]
		})
		audent.RegisterGetEntry(func(id audids.ID) audent.Entry {
			fixtureMx.Lock()
			defer fixtureMx.Unlock()
			return fixtureEnts[id]
		})
	})

	m := audmod.New("go.example.com/m", "go.mod")
	if m == nil {
		t.Fatal("failed to build fixture module")
	}

	fixtureMx.Lock()
	fixtureMods[m.GetID()] = m
	fixtureMx.Unlock()

	p := audpkg.New(m.GetID(), "go.example.com/m/sub/file.go")
	if p == nil {
		t.Fatal("failed to build fixture package")
	}

	fixtureMx.Lock()
	fixturePkgs[p.GetID()] = p
	fixtureMx.Unlock()

	return m, p
}

// registerEntry adds e to the fixture entry registry (used by GetDepend).
func registerEntry(t *testing.T, e audent.Entry) audent.Entry {
	t.Helper()
	checkNotNil(t, e)
	fixtureMx.Lock()
	fixtureEnts[e.GetID()] = e
	fixtureMx.Unlock()
	return e
}

// newTestEntry builds a valid function entry on the given package for the tests.
func newTestEntry(t *testing.T, pkgID audids.ID, name string) audent.Entry {
	t.Helper()
	e := audent.New(pkgID, name, "func()", audtps.EntryFunction, "go", []byte("func "+name+"() {}"))
	checkNotNil(t, e)
	return e
}

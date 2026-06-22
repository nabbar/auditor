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

package manager_test

import (
	"context"
	"testing"
	"time"

	audent "github.com/nabbar/auditor/pkg/data/entry"
	auddbm "github.com/nabbar/auditor/pkg/data/manager"
	audpkg "github.com/nabbar/auditor/pkg/data/pkg"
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

// mockUxi is a no-op implementation of auduxi.Manager used to build a Manager.
type mockUxi struct {
	ctx context.Context
}

var _ auduxi.Manager = (*mockUxi)(nil)

func newMockUxi() *mockUxi { return &mockUxi{ctx: context.Background()} }

// newMockUxiCtx builds a mock UXI wrapping the given context (for
// Deadline/Done/Err/Value coverage).
func newMockUxiCtx(ctx context.Context) *mockUxi { return &mockUxi{ctx: ctx} }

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

// newTestManager builds a Manager and wires the package-level getters that
// pkg.New / entry.New rely on to the manager's own lookups.
func newTestManager(t *testing.T) (auddbm.Manager, *auddbm.Linker) {
	t.Helper()

	mgr, lnk := auddbm.New(newMockUxi())
	checkNotNil(t, mgr)
	checkNotNil(t, lnk)

	audpkg.RegisterGetModule(mgr.ModGet)
	audent.RegisterGetPackage(mgr.PkgGet)
	audent.RegisterGetEntry(mgr.EntGet)

	return mgr, lnk
}

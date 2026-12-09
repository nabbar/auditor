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

package pkg_test

import (
	"sync"
	"testing"

	audids "github.com/nabbar/auditor/pkg/data/id"
	audmod "github.com/nabbar/auditor/pkg/data/mod"
	audpkg "github.com/nabbar/auditor/pkg/data/pkg"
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

// moduleRegistry is a test-local replacement for the global module getter
// used by pkg.New: audpkg.RegisterGetModule is wired once to this registry.
var (
	moduleRegistry   = make(map[audids.ID]audmod.Module)
	moduleRegistryMx sync.Mutex
	moduleRegistryOn sync.Once
)

// registerModule adds m to the test registry and wires audpkg.RegisterGetModule
// to it (once for the whole test package).
func registerModule(t *testing.T, m audmod.Module) audmod.Module {
	t.Helper()
	checkNotNil(t, m)
	moduleRegistryOn.Do(func() {
		audpkg.RegisterGetModule(func(id audids.ID) audmod.Module {
			moduleRegistryMx.Lock()
			defer moduleRegistryMx.Unlock()
			return moduleRegistry[id]
		})
	})
	moduleRegistryMx.Lock()
	moduleRegistry[m.GetID()] = m
	moduleRegistryMx.Unlock()
	return m
}

// newTestModule registers and returns a local (non-vendor) module.
func newTestModule(t *testing.T, path string) audmod.Module {
	t.Helper()
	return registerModule(t, audmod.New(path, "go.mod"))
}

// mustVendorModule registers and returns a vendor module (no go.mod file).
func mustVendorModule(t *testing.T) audmod.Module {
	t.Helper()
	m := audmod.New("go.example.com/dep", "")
	if m == nil {
		t.Fatal("failed to build vendor module")
	}
	return registerModule(t, m)
}

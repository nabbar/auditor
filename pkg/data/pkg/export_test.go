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

package pkg

import (
	"testing"

	audids "github.com/nabbar/auditor/pkg/data/id"
)

// export_test.go (white-box): exposes the private helpers so their defensive
// branches can be covered from the test binary.

// ExportUnmarshallApply exposes the private (*mdl).unmarshallApply.
func ExportUnmarshallApply(o *mdl, v *Export) error {
	return o.unmarshallApply(v)
}

// TestExportUnmarshallApplyNil verifies that unmarshallApply(nil) returns an error (B13 guard).
func TestExportUnmarshallApplyNil(t *testing.T) {
	o := Empty().(*mdl)
	if err := ExportUnmarshallApply(o, nil); err == nil {
		t.Fatal("unmarshallApply(nil) must return an error")
	}
}

// TestExportGetModuleNilGetter verifies that GetModule returns nil instead of panicking when the module resolver is nil or unregistered (R12 guard).
func TestExportGetModuleNilGetter(t *testing.T) {
	old := fmg
	defer func() { fmg = old }()

	fmg = nil
	if m := GetModule(audids.ID(1)); m != nil {
		t.Fatalf("GetModule with nil getter must return nil, got %#v", m)
	}

	// restore through the exported alias to also cover RegisterGetModule(nil)
	RegisterGetModule(nil)
	if m := GetModule(audids.ID(1)); m != nil {
		t.Fatalf("GetModule after RegisterGetModule(nil) must return nil, got %#v", m)
	}
}

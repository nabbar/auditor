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

package entry

import (
	"testing"

	audids "github.com/nabbar/auditor/pkg/data/id"
)

// export_test.go (white-box): exposes the private helpers so their defensive
// branches can be covered from the test binary.

// ExportUnmarshallApply exposes the private (*mdl).unmarshallApply.
func ExportUnmarshallApply(o *mdl, v *Export, mode uint8) error {
	return o.unmarshallApply(v, mode)
}

// TestExportUnmarshallApplyNil verifies that unmarshallApply(nil) returns an error in both JSON and CBOR modes (B13/B23 guard).
func TestExportUnmarshallApplyNil(t *testing.T) {
	o := Empty().(*mdl)
	if err := ExportUnmarshallApply(o, nil, modeJSON); err == nil {
		t.Fatal("unmarshallApply(nil) must return an error")
	}
	if err := ExportUnmarshallApply(o, nil, modeCBOR); err == nil {
		t.Fatal("unmarshallApply(nil) must return an error")
	}
}

// TestExportGettersNilRegistry verifies that the package/entry getters return nil instead of panicking when no resolver is registered (B35 guard).
func TestExportGettersNilRegistry(t *testing.T) {
	oldP, oldE := fpg, feg
	defer func() { fpg, feg = oldP, oldE }()

	fpg = nil
	if p := getPackage(audids.ID(1)); p != nil {
		t.Fatalf("getPackage with nil registry must return nil, got %#v", p)
	}

	feg = nil
	if e := getEntry(audids.ID(1)); e != nil {
		t.Fatalf("getEntry with nil registry must return nil, got %#v", e)
	}
}

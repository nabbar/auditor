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

package params

import "testing"

// export_test.go (white-box): exposes the private unmarshallApply helper so
// its defensive branch can be covered from the test binary.

// ExportUnmarshallApply exposes the private (*mdl).unmarshallApply.
func ExportUnmarshallApply(o *mdl, v *Export) error {
	return o.unmarshallApply(v)
}

// TestExportUnmarshallApplyNil verifies that unmarshallApply(nil) returns an error (B13/B24 guard).
func TestExportUnmarshallApplyNil(t *testing.T) {
	o := Empty().(*mdl)
	if err := ExportUnmarshallApply(o, nil); err == nil {
		t.Fatal("unmarshallApply(nil) must return an error")
	}
}

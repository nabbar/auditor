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

package tools_test

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	audtls "github.com/nabbar/auditor/pkg/tools"
)

// TestGetSliceStringerBasic verifies that a map of stringers is converted
// to a map of their String() representations, keyed by the original keys.
func TestGetSliceStringerBasic(t *testing.T) {
	m := map[int]fmt.Stringer{
		0: stringer{"alpha"},
		1: stringer{"beta"},
		2: stringer{"gamma"},
	}

	r := audtls.GetSliceStringer(m)
	checkEqual(t, len(r), 3)
	checkEqual(t, r[0], "alpha")
	checkEqual(t, r[1], "beta")
	checkEqual(t, r[2], "gamma")
}

// TestGetSliceStringerNilEntries is a regression test for B21/B22: a nil
// fmt.Stringer in the map must render as an empty string, not panic.
func TestGetSliceStringerNilEntries(t *testing.T) {
	m := map[int]fmt.Stringer{
		0: stringer{"keep"},
		1: nil, // nil placeholder: must not panic (B21/B22)
		2: stringer{"tail"},
	}

	r := audtls.GetSliceStringer(m)
	checkEqual(t, len(r), 3)
	checkEqual(t, r[0], "keep")
	checkEqual(t, r[1], "") // nil rendered as empty string
	checkEqual(t, r[2], "tail")
}

// TestGetSliceStringerEmpty verifies that an empty (or nil) map yields an
// empty result map, not nil.
func TestGetSliceStringerEmpty(t *testing.T) {
	r := audtls.GetSliceStringer(map[int]fmt.Stringer{})
	checkTrue(t, r != nil, "result map must be non-nil even for an empty input")
	checkEqual(t, len(r), 0)

	rNil := audtls.GetSliceStringer(map[int]fmt.Stringer(nil))
	checkTrue(t, rNil != nil, "result map must be non-nil even for a nil input")
	checkEqual(t, len(rNil), 0)
}

// TestGetSliceStringerStringKeys verifies the helper works with string keys
// (the generic constraint C cmp.Ordered is satisfied by string).
func TestGetSliceStringerStringKeys(t *testing.T) {
	m := map[string]fmt.Stringer{
		"a": stringer{"first"},
		"b": nil,
	}

	r := audtls.GetSliceStringer(m)
	checkEqual(t, len(r), 2)
	checkEqual(t, r["a"], "first")
	checkEqual(t, r["b"], "")
}

// TestGetMaxSlicesMapKeys verifies that GetMaxSlices returns the largest key
// of a map, regardless of the iteration order.
func TestGetMaxSlicesMapKeys(t *testing.T) {
	m := map[int]string{2: "b", 5: "e", 1: "a", 4: "d"}
	checkEqual(t, audtls.GetMaxSlices(maps.Keys(m)), 5)
}

// TestGetMaxSlicesSliceValues verifies the helper with a slice sequence and
// with negative values.
func TestGetMaxSlicesSliceValues(t *testing.T) {
	checkEqual(t, audtls.GetMaxSlices(slices.Values([]int{-3, -1, -7})), -1)
	checkEqual(t, audtls.GetMaxSlices(slices.Values([]string{"a", "z", "m"})), "z")
}

// TestGetMaxSlicesSingleElement verifies the degenerate case of a one-element
// sequence.
func TestGetMaxSlicesSingleElement(t *testing.T) {
	checkEqual(t, audtls.GetMaxSlices(slices.Values([]int{42})), 42)
}

// TestGetMaxSlicesEmpty verifies that an empty sequence yields the zero value
// of the element type instead of panicking.
func TestGetMaxSlicesEmpty(t *testing.T) {
	checkEqual(t, audtls.GetMaxSlices(maps.Keys(map[int]string{})), 0)
	checkEqual(t, audtls.GetMaxSlices(slices.Values([]int{})), 0)
	checkEqual(t, audtls.GetMaxSlices(maps.Keys(map[string]int(nil))), "")
}

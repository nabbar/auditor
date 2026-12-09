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

package tools

import (
	"cmp"
	"fmt"
	"iter"
	"maps"
	"slices"
)

// GetSliceStringer converts a map of fmt.Stringer values to a map of their
// string representations, keyed by the original keys.
//
// This generic helper function takes a map of any value type T that implements
// the fmt.Stringer interface and returns a corresponding map of string
// representations. The keys are iterated in ascending order. For each value in
// the input map, the function calls its String() method to generate the textual
// representation; a nil value renders as an empty string.
//
// The returned map has the same keys as the input map, each entry corresponding
// to the String() output of the input value of the same key.
//
// This function is particularly useful for generating comparable string maps
// from complex data structures when performing equality checks, sorting
// operations, or serialization.
//
// Parameters:
//   - l: A map of type T where T implements the fmt.Stringer interface, keyed
//     by an ordered type C.
//
// Returns:
//   - A map of strings containing the String() representation of each value in
//     the input map, keyed by the original keys; nil values render as empty strings.
//
// Example usage:
//
//	inputs := map[int]Params{0: param0, 1: param1, 2: param2}
//	rendered := GetSliceStringer(inputs)
//	// Returns map[int]string{0: "param0", 1: "param1", 2: "param2"}
func GetSliceStringer[C cmp.Ordered, T fmt.Stringer](l map[C]T) map[C]string {
	var (
		r = make(map[C]string)
		v fmt.Stringer
	)

	for _, i := range slices.Sorted(maps.Keys(l)) {
		v = l[i]
		if v != nil {
			r[i] = v.String()
		} else {
			r[i] = ""
		}
	}

	return r
}

// GetMaxSlices returns the largest element of the given sequence.
//
// The sequence is fully consumed and sorted in ascending order, so the last
// element is the maximum. This generic helper works with any ordered type C
// (numbers, strings, ...) and with any iterator sequence, such as the one
// produced by maps.Keys or slices.Values.
//
// When the sequence is empty, the zero value of C is returned.
//
// Parameters:
//   - s: The sequence of elements to scan, for example maps.Keys(m) or
//     slices.Values(slice).
//
// Returns:
//   - C: The largest element of the sequence, or the zero value of C when
//     the sequence is empty.
//
// Example usage:
//
//	m := map[int]string{2: "b", 5: "e", 1: "a"}
//	max := GetMaxSlices(maps.Keys(m))
//	// Returns 5
func GetMaxSlices[C cmp.Ordered](s iter.Seq[C]) C {
	var l = slices.Sorted(s)
	if len(l) < 1 {
		var zero C
		return zero
	}
	return l[len(l)-1]
}

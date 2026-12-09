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

package status

import "strings"

// The bit-field constants of the Status type.
//
// Each constant corresponds to a single bit position and is a power of two,
// so that the constants can be combined with the bitwise OR operator to
// build any valid status value. Each constant represents one processing
// phase that can be independently set or cleared without affecting the
// other phases.
//
// The constants are grouped in a single block because they belong to the
// same enumeration and share the same Status type. The first constant,
// None, is the default value of a Status and the zero value of the type;
// it represents a status where no processing phase has been completed.
const (
	// None indicates that no processing phase is active. It is the
	// default, zero value.
	None Status = 0

	// Parsed indicates that the AST parsing phase has completed. Bit 0.
	Parsed Status = 1 << 0

	// Vendor indicates that the AST vendor resolution phase has completed.
	// Bit 1.
	Vendor Status = 1 << 1

	// Analyzed indicates that the summary analysis phase has completed.
	// Bit 2.
	Analyzed Status = 1 << 2

	// Audited1 indicates that the first audit report has been generated.
	// Bit 3.
	Audited1 Status = 1 << 3

	// Audited2 indicates that the second audit report has been generated.
	// Bit 4.
	Audited2 Status = 1 << 4

	// Audited3 indicates that the third audit report has been generated.
	// Bit 5.
	Audited3 Status = 1 << 5

	// Audited4 indicates that the fourth audit report has been generated.
	// Bit 6.
	Audited4 Status = 1 << 6

	// Outdated indicates that the item has been marked as out of date.
	// Bit 7.
	Outdated Status = 1 << 7
)

// The textual representations of the status phases.
//
// These string constants are the tokens accepted by Parse and produced by
// String. They match the names of the exported phase constants. Parse
// compares input tokens against these values after lowercasing, so the
// comparison is case-insensitive.
const (
	strNone     = "None"
	strParsed   = "Parsed"
	strVendor   = "Vendor"
	strAnalyzed = "Analyzed"
	strAudited1 = "Audited1"
	strAudited2 = "Audited2"
	strAudited3 = "Audited3"
	strAudited4 = "Audited4"
	strOutdated = "Outdated"
)

// Status is a bit-field type that tracks which processing phases have been
// completed for an audit item.
//
// Each bit corresponds to a distinct phase (see the package constants).
// Because it is a bit field, multiple phases can be active at the same time,
// and each of them can be set or cleared without disturbing the others.
//
// The type is an uint8, so it stays small and can be stored as a single byte
// in the serialized documents.
type Status uint8

// New returns a zero-valued Status with all the phases unset.
//
// The returned value is the same as the None constant: no processing phase is
// active, which is the state of an element that has not been processed yet.
//
// Returns:
//   - Status: A new status where every phase is unset.
func New() Status {
	return Status(0)
}

// Get constructs a Status from the given raw uint8 value. The caller is
// responsible for ensuring the value represents a valid combination of
// the defined phase bits. Any value outside the defined bit positions is
// silently accepted, as the Status type is a defined type with uint8 as its
// underlying type, not an alias.
//
// Parameters:
//   - i: The raw uint8 value to convert to a Status.
//
// Returns:
//   - Status: The status constructed from the given raw value.
func Get(i uint8) Status {
	return Status(i)
}

// Parse returns a Status by interpreting a comma-separated list of phase
// names (for example "Parsed,Analyzed").
//
// Each recognized name sets the corresponding bit. The names are compared
// after a trimming of the surrounding spaces, so "Parsed, Analyzed" is
// accepted as well. The unrecognized names and the empty names are silently
// ignored. The occurrence of the "None" name clears every previously set
// bit. The comparison is case-insensitive because each token is lowercased
// before matching against the lowercased phase name constants.
//
// Parameters:
//   - s: The comma-separated list of the phase names to decode.
//
// Returns:
//   - Status: The status built from the recognized phase names.
func Parse(s string) Status {
	var (
		r = None
		p = strings.Split(s, ",")
	)

	for _, v := range p {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case strings.ToLower(strNone):
			r = r.SetNone()
		case strings.ToLower(strParsed):
			r = r.SetParsed()
		case strings.ToLower(strVendor):
			r = r.SetVendor()
		case strings.ToLower(strAnalyzed):
			r = r.SetAnalyzed()
		case strings.ToLower(strAudited1):
			r = r.SetAudited1()
		case strings.ToLower(strAudited2):
			r = r.SetAudited2()
		case strings.ToLower(strAudited3):
			r = r.SetAudited3()
		case strings.ToLower(strAudited4):
			r = r.SetAudited4()
		case strings.ToLower(strOutdated):
			r = r.SetOutdated()
		}
	}

	return r
}

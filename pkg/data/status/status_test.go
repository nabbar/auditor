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

package status_test

import (
	"encoding/json"
	"testing"

	"github.com/fxamacker/cbor/v2"
	audsts "github.com/nabbar/auditor/pkg/data/status"
)

// TestStatusNewGet verifies New (None) and Get (numeric value to status).
func TestStatusNewGet(t *testing.T) {
	checkEqual(t, audsts.New(), audsts.None)
	checkEqual(t, audsts.Get(3), audsts.Parsed|audsts.Vendor)
	checkEqual(t, audsts.Get(255).Uint8(), uint8(255))
}

// TestStatusBits verifies set/unset/is for every status bit, the None zero value and the String rendering.
func TestStatusBits(t *testing.T) {
	bits := []struct {
		name  string
		bit   audsts.Status
		set   func(audsts.Status) audsts.Status
		unset func(audsts.Status) audsts.Status
		is    func(audsts.Status) bool
	}{
		{"Parsed", audsts.Parsed, audsts.Status.SetParsed, audsts.Status.UnSetParsed, audsts.Status.IsParsed},
		{"Vendor", audsts.Vendor, audsts.Status.SetVendor, audsts.Status.UnSetVendor, audsts.Status.IsVendor},
		{"Analyzed", audsts.Analyzed, audsts.Status.SetAnalyzed, audsts.Status.UnSetAnalyzed, audsts.Status.IsAnalyzed},
		{"Audited1", audsts.Audited1, audsts.Status.SetAudited1, audsts.Status.UnSetAudited1, audsts.Status.IsAudited1},
		{"Audited2", audsts.Audited2, audsts.Status.SetAudited2, audsts.Status.UnSetAudited2, audsts.Status.IsAudited2},
		{"Audited3", audsts.Audited3, audsts.Status.SetAudited3, audsts.Status.UnSetAudited3, audsts.Status.IsAudited3},
		{"Audited4", audsts.Audited4, audsts.Status.SetAudited4, audsts.Status.UnSetAudited4, audsts.Status.IsAudited4},
		{"Outdated", audsts.Outdated, audsts.Status.SetOutdated, audsts.Status.UnSetOutdated, audsts.Status.IsOutdated},
	}

	var all audsts.Status
	for _, b := range bits {
		s := b.set(audsts.New())
		checkTrue(t, b.is(s), b.name+" must be set")
		all = b.set(all)

		s = b.unset(s)
		checkTrue(t, !b.is(s), b.name+" must be unset")
	}

	checkTrue(t, audsts.New().IsNone(), "zero value must be None")
	checkEqual(t, all.SetNone(), audsts.None)
	checkEqual(t, all.String(), "Parsed,Vendor,Analyzed,Audited1,Audited2,Audited3,Audited4,Outdated")
	checkEqual(t, audsts.None.String(), "None")
}

// TestStatusParse verifies Parse on names, comma-separated lists, whitespace/case variants and garbage.
func TestStatusParse(t *testing.T) {
	checkEqual(t, audsts.Parse("Parsed"), audsts.Parsed)
	checkEqual(t, audsts.Parse("Parsed,Vendor"), audsts.Parsed|audsts.Vendor)
	checkEqual(t, audsts.Parse(" parsed , VENDOR "), audsts.Parsed|audsts.Vendor)
	checkEqual(t, audsts.Parse("None"), audsts.None)
	checkEqual(t, audsts.Parse("garbage"), audsts.None)
	checkEqual(t, audsts.Parse(""), audsts.None)
}

// TestStatusJSONRoundTrip verifies the status JSON round trip and its lowercase string form.
func TestStatusJSONRoundTrip(t *testing.T) {
	s := audsts.Parsed | audsts.Vendor | audsts.Outdated

	p, err := json.Marshal(s)
	checkNoErr(t, err)
	checkEqual(t, string(p), `"parsed,vendor,outdated"`)

	var got audsts.Status
	checkNoErr(t, json.Unmarshal(p, &got))
	checkEqual(t, got, s)
}

// TestStatusJSONNumeric verifies that a JSON number decodes through Get (D19: the number 0 is excluded).
func TestStatusJSONNumeric(t *testing.T) {
	var got audsts.Status
	checkNoErr(t, json.Unmarshal([]byte(`1`), &got))
	checkEqual(t, got, audsts.Parsed)
}

// TestStatusJSONEmptyValues verifies that "unknown" and empty strings decode to None without error.
func TestStatusJSONEmptyValues(t *testing.T) {
	for _, p := range []string{`"unknown"`, `""`} {
		var got audsts.Status
		checkNoErr(t, json.Unmarshal([]byte(p), &got))
		checkEqual(t, got, audsts.None)
	}
}

// TestStatusJSONInvalid verifies that garbage strings and JSON objects are rejected.
func TestStatusJSONInvalid(t *testing.T) {
	var got audsts.Status
	checkErr(t, json.Unmarshal([]byte(`"garbage"`), &got))
	checkErr(t, json.Unmarshal([]byte(`{}`), &got))
}

// TestStatusCBORRoundTrip verifies the status CBOR and binary round trips.
func TestStatusCBORRoundTrip(t *testing.T) {
	s := audsts.Analyzed | audsts.Audited1

	p, err := cbor.Marshal(s)
	checkNoErr(t, err)

	var got audsts.Status
	checkNoErr(t, cbor.Unmarshal(p, &got))
	checkEqual(t, got, s)

	b, err := s.MarshalBinary()
	checkNoErr(t, err)
	var gotB audsts.Status
	checkNoErr(t, gotB.UnmarshalBinary(b))
	checkEqual(t, gotB, s)
}

// TestStatusText verifies MarshalText/UnmarshalText round trip and garbage rejection.
func TestStatusText(t *testing.T) {
	p, err := audsts.Vendor.MarshalText()
	checkNoErr(t, err)
	checkEqual(t, string(p), "vendor")

	var got audsts.Status
	checkNoErr(t, got.UnmarshalText([]byte("ANALYZED")))
	checkEqual(t, got, audsts.Analyzed)

	checkErr(t, got.UnmarshalText([]byte("garbage")))
}

// TestStatusParseMixedTokens verifies that Parse ignores unknown tokens and accumulates known ones case-insensitively.
func TestStatusParseMixedTokens(t *testing.T) {
	// unknown tokens are ignored, known ones accumulate
	checkEqual(t, audsts.Parse("Parsed,garbage,Vendor"), audsts.Parsed|audsts.Vendor)
	checkEqual(t, audsts.Parse("AUDITED4, audited4"), audsts.Audited4)
}

// TestStatusGetZero verifies that Get(0) is None.
func TestStatusGetZero(t *testing.T) {
	checkEqual(t, audsts.Get(0), audsts.None)
}

// TestStatusCBORPaths verifies UnmarshalCBOR on string, numeric and "unknown" payloads plus invalid bytes.
func TestStatusCBORPaths(t *testing.T) {
	var got audsts.Status

	// string payload
	s, err := cbor.Marshal("Parsed,Vendor")
	checkNoErr(t, err)
	checkNoErr(t, got.UnmarshalCBOR(s))
	checkEqual(t, got, audsts.Parsed|audsts.Vendor)

	// numeric payload
	n, err := cbor.Marshal(uint8(audsts.Analyzed.Uint8()))
	checkNoErr(t, err)
	checkNoErr(t, got.UnmarshalCBOR(n))
	checkEqual(t, got, audsts.Analyzed)

	// "unknown" maps to None without error
	u, err := cbor.Marshal("unknown")
	checkNoErr(t, err)
	checkNoErr(t, got.UnmarshalCBOR(u))
	checkEqual(t, got, audsts.None)

	// invalid payload
	checkErr(t, got.UnmarshalCBOR([]byte{0xff}))
}

// TestStatusJSONNullAndText verifies that a JSON null decodes to None and that UnmarshalText accepts lowercase names.
func TestStatusJSONNullAndText(t *testing.T) {
	var got audsts.Status
	// JSON null unmarshals into the zero string, which maps to None
	checkNoErr(t, json.Unmarshal([]byte(`null`), &got))
	checkEqual(t, got, audsts.None)

	checkNoErr(t, got.UnmarshalText([]byte("outdated")))
	checkEqual(t, got, audsts.Outdated)
}

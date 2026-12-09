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

package types_test

import (
	"encoding/json"
	"testing"

	"github.com/fxamacker/cbor/v2"
	audtps "github.com/nabbar/auditor/pkg/data/types"
)

// TestCodeTypeString verifies the String rendering of every code type, EntryNone and unknown values.
func TestCodeTypeString(t *testing.T) {
	cases := []struct {
		ct   audtps.CodeType
		want string
	}{
		{audtps.EntryFunction, "FUNCTION"},
		{audtps.EntryStruct, "STRUCT"},
		{audtps.EntryInterface, "INTERFACE"},
		{audtps.EntryPrimitive, "PRIMITIVE"},
		{audtps.EntryCustom, "CUSTOM"},
		{audtps.EntryConstant, "CONSTANT"},
		{audtps.EntryVariable, "VARIABLE"},
		{audtps.EntryDepend, "DEPEND"},
		{audtps.EntryNone, ""},
		{audtps.CodeType(200), ""},
	}
	for _, c := range cases {
		checkEqual(t, c.ct.String(), c.want)
	}
}

// TestCodeTypeUint8 verifies the Uint8 accessor on known and zero code types.
func TestCodeTypeUint8(t *testing.T) {
	checkEqual(t, audtps.EntryDepend.Uint8(), uint8(8))
	checkEqual(t, audtps.EntryNone.Uint8(), uint8(0))
}

// TestCodeTypeParse verifies Parse case-insensitively, with whitespace, and its EntryNone fallback on garbage.
func TestCodeTypeParse(t *testing.T) {
	checkEqual(t, audtps.Parse("FUNCTION"), audtps.EntryFunction)
	checkEqual(t, audtps.Parse("function"), audtps.EntryFunction)
	checkEqual(t, audtps.Parse("  Struct "), audtps.EntryStruct)
	checkEqual(t, audtps.Parse("DEPEND"), audtps.EntryDepend)
	checkEqual(t, audtps.Parse("garbage"), audtps.EntryNone)
	checkEqual(t, audtps.Parse(""), audtps.EntryNone)
}

// TestCodeTypeGet verifies the Get round trip over List() and the EntryNone fallback for unknown values.
func TestCodeTypeGet(t *testing.T) {
	for _, ct := range audtps.List() {
		checkEqual(t, audtps.Get(ct.Uint8()), ct)
	}
	checkEqual(t, audtps.Get(200), audtps.EntryNone)
}

// TestCodeTypeList verifies that List and EntryTypeList both exclude EntryDepend (not a real code element).
func TestCodeTypeList(t *testing.T) {
	// List and EntryTypeList both exclude EntryDepend (not a real code element)
	checkEqual(t, len(audtps.List()), 7)
	checkEqual(t, len(audtps.EntryTypeList()), 7)
}

// TestCodeTypeNeedString verifies the NeedString flag per code type.
func TestCodeTypeNeedString(t *testing.T) {
	checkTrue(t, !audtps.EntryFunction.NeedString(), "FUNCTION needs no string")
	checkTrue(t, !audtps.EntryStruct.NeedString(), "STRUCT needs no string")
	checkTrue(t, audtps.EntryPrimitive.NeedString(), "PRIMITIVE needs a string")
	checkTrue(t, audtps.EntryDepend.NeedString(), "DEPEND needs a string")
	checkTrue(t, audtps.EntryNone.NeedString(), "NONE needs a string")
}

// TestCodeTypeJSONRoundTrip verifies the JSON round trip of every listed code type.
func TestCodeTypeJSONRoundTrip(t *testing.T) {
	for _, ct := range audtps.List() {
		p, err := json.Marshal(ct)
		checkNoErr(t, err)

		var got audtps.CodeType
		checkNoErr(t, json.Unmarshal(p, &got))
		checkEqual(t, got, ct)
	}
}

// TestCodeTypeJSONNoneIsUnknown verifies that EntryNone marshals as "unknown" in JSON and reads back as EntryNone (D16).
func TestCodeTypeJSONNoneIsUnknown(t *testing.T) {
	p, err := json.Marshal(audtps.EntryNone)
	checkNoErr(t, err)
	checkEqual(t, string(p), `"unknown"`)

	var got audtps.CodeType
	checkNoErr(t, json.Unmarshal(p, &got))
	checkEqual(t, got, audtps.EntryNone)
}

// TestCodeTypeJSONNumeric verifies that a JSON number decodes through Get (D19: the number 0 is excluded).
func TestCodeTypeJSONNumeric(t *testing.T) {
	var got audtps.CodeType
	checkNoErr(t, json.Unmarshal([]byte(`2`), &got))
	checkEqual(t, got, audtps.EntryStruct)
}

// TestCodeTypeJSONInvalid verifies that garbage strings and JSON objects are rejected.
func TestCodeTypeJSONInvalid(t *testing.T) {
	var got audtps.CodeType
	checkErr(t, json.Unmarshal([]byte(`"garbage"`), &got))
	checkErr(t, json.Unmarshal([]byte(`{}`), &got))
}

// TestCodeTypeCBORRoundTrip verifies the CBOR round trip of every listed code type.
func TestCodeTypeCBORRoundTrip(t *testing.T) {
	for _, ct := range audtps.List() {
		p, err := cbor.Marshal(ct)
		checkNoErr(t, err)

		var got audtps.CodeType
		checkNoErr(t, cbor.Unmarshal(p, &got))
		checkEqual(t, got, ct)
	}
}

// TestCodeTypeBinaryAndText verifies the binary and text marshal/unmarshal paths, including the "unknown" text form.
func TestCodeTypeBinaryAndText(t *testing.T) {
	p, err := audtps.EntryInterface.MarshalBinary()
	checkNoErr(t, err)

	var got audtps.CodeType
	checkNoErr(t, got.UnmarshalBinary(p))
	checkEqual(t, got, audtps.EntryInterface)

	tp, err := audtps.EntryVariable.MarshalText()
	checkNoErr(t, err)
	checkEqual(t, string(tp), "variable")

	var gt audtps.CodeType
	checkNoErr(t, gt.UnmarshalText([]byte("CONSTANT")))
	checkEqual(t, gt, audtps.EntryConstant)

	checkNoErr(t, gt.UnmarshalText([]byte("unknown")))
	checkEqual(t, gt, audtps.EntryNone)
}

// TestCodeTypeNeedStringSweep verifies NeedString for every code type including unknown values.
func TestCodeTypeNeedStringSweep(t *testing.T) {
	cases := []struct {
		ct   audtps.CodeType
		want bool
	}{
		{audtps.EntryFunction, false},
		{audtps.EntryStruct, false},
		{audtps.EntryInterface, false},
		{audtps.EntryPrimitive, true},
		{audtps.EntryCustom, true},
		{audtps.EntryConstant, true},
		{audtps.EntryVariable, true},
		{audtps.EntryDepend, true},
		{audtps.EntryNone, true},
		{audtps.CodeType(200), true},
	}
	for _, c := range cases {
		checkEqual(t, c.ct.NeedString(), c.want)
	}
}

// TestCodeTypeGetDepend verifies that Get resolves EntryDepend even though it is excluded from List.
func TestCodeTypeGetDepend(t *testing.T) {
	// EntryDepend is a valid code but excluded from List()
	checkEqual(t, audtps.Get(audtps.EntryDepend.Uint8()), audtps.EntryDepend)
}

// TestCodeTypeCBORNoneAndNumeric verifies the CBOR paths: EntryNone as "unknown", numeric payload via Get, invalid bytes rejected.
func TestCodeTypeCBORNoneAndNumeric(t *testing.T) {
	// EntryNone marshals as the "unknown" string in CBOR too
	p, err := audtps.EntryNone.MarshalCBOR()
	checkNoErr(t, err)

	var got audtps.CodeType
	checkNoErr(t, got.UnmarshalCBOR(p))
	checkEqual(t, got, audtps.EntryNone)

	// numeric CBOR payload decodes through Get
	n, err := cbor.Marshal(uint8(audtps.EntryInterface.Uint8()))
	checkNoErr(t, err)
	checkNoErr(t, got.UnmarshalCBOR(n))
	checkEqual(t, got, audtps.EntryInterface)

	// invalid CBOR payload
	checkErr(t, got.UnmarshalCBOR([]byte{0xff}))
}

// TestCodeTypeMarshalTextNone verifies that EntryNone marshals to an empty text.
func TestCodeTypeMarshalTextNone(t *testing.T) {
	p, err := audtps.EntryNone.MarshalText()
	checkNoErr(t, err)
	checkEqual(t, string(p), "")
}

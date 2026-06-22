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

package params_test

import (
	"encoding/json"
	"testing"

	"github.com/fxamacker/cbor/v2"
	audprm "github.com/nabbar/auditor/pkg/data/params"
	audtps "github.com/nabbar/auditor/pkg/data/types"
)

// TestParamsNewAndEmpty verifies the New/Empty emptiness contract.
func TestParamsNewAndEmpty(t *testing.T) {
	p := newTestParams()
	checkTrue(t, !p.IsEmpty(), "New with type info must not be empty")

	checkTrue(t, audprm.Empty().IsEmpty(), "Empty() must be empty")
	checkTrue(t, audprm.New("", audtps.EntryNone).IsEmpty(), "New with EntryNone and no string must be empty")
}

// TestParamsTypeAccessors verifies GetType/GetTypeCode/GetTypeString/String on primitive and function params.
func TestParamsTypeAccessors(t *testing.T) {
	p := audprm.New("int", audtps.EntryPrimitive)

	c, s := p.GetType()
	checkEqual(t, c, audtps.EntryPrimitive)
	checkEqual(t, s, "int")
	checkEqual(t, p.GetTypeCode(), audtps.EntryPrimitive)
	checkEqual(t, p.GetTypeString(), "PRIMITIVE: int")
	checkEqual(t, p.String(), "PRIMITIVE: int")

	f := audprm.New("", audtps.EntryFunction)
	checkEqual(t, f.GetTypeString(), "FUNCTION")
}

// TestParamsNamePackageSummary verifies the name, package and summary accessors.
func TestParamsNamePackageSummary(t *testing.T) {
	p := newTestParams()

	p.SetName("count")
	checkEqual(t, p.GetName(), "count")

	p.SetPackage("go.example.com/x/y")
	checkEqual(t, p.GetPackage(), "go.example.com/x/y")

	p.SetSummary("a counter")
	checkEqual(t, p.GetSummary(), "a counter")
}

// TestParamsInputOutputMaps verifies the input/output maps: Set replaces, Get returns copies, Upd only replaces an existing key and never inserts a new one.
func TestParamsInputOutputMaps(t *testing.T) {
	p := newTestParams()

	checkEqual(t, len(p.GetInput()), 0)
	checkEqual(t, len(p.GetOutput()), 0)

	in := map[int]audprm.Params{0: audprm.New("string", audtps.EntryPrimitive)}
	p.SetInput(in)
	checkEqual(t, len(p.GetInput()), 1)
	checkEqual(t, p.GetInput()[0].GetTypeCode(), audtps.EntryPrimitive)

	// GetInput returns copies: mutating the returned map must not affect the model
	got := p.GetInput()
	got[99] = audprm.New("bool", audtps.EntryPrimitive)
	checkEqual(t, len(p.GetInput()), 1)

	// UpdInput only replaces an existing key, it never inserts a new one
	p.UpdInput(0, audprm.New("bool", audtps.EntryPrimitive))
	checkEqual(t, len(p.GetInput()), 1)
	checkEqual(t, p.GetInput()[0].GetTypeCode(), audtps.EntryPrimitive)

	p.UpdInput(99, audprm.New("bool", audtps.EntryPrimitive))
	checkEqual(t, len(p.GetInput()), 1)

	p.DelInput()
	checkEqual(t, len(p.GetInput()), 0)

	p.SetOutput(map[int]audprm.Params{0: audprm.New("error", audtps.EntryCustom)})
	checkEqual(t, len(p.GetOutput()), 1)
	p.UpdOutput(0, audprm.New("error", audtps.EntryCustom))
	// UpdOutput only replaces an existing key, it never inserts a new one
	p.UpdOutput(99, audprm.New("any", audtps.EntryCustom))
	checkEqual(t, len(p.GetOutput()), 1)
	p.DelOutput()
	checkEqual(t, len(p.GetOutput()), 0)
}

// TestParamsIsEqual verifies IsEqual on name, package, nested inputs and emptiness.
func TestParamsIsEqual(t *testing.T) {
	a := newTestParams()
	b := newTestParams()
	checkTrue(t, a.IsEqual(b), "identical params must be equal")

	b.SetName("other")
	checkTrue(t, !a.IsEqual(b), "different name must differ")

	c := newTestParams()
	c.SetPackage("go.example.com/x/y")
	checkTrue(t, !a.IsEqual(c), "different package must differ")

	d := newTestParams()
	d.SetInput(map[int]audprm.Params{0: audprm.New("int", audtps.EntryPrimitive)})
	checkTrue(t, !a.IsEqual(d), "different inputs must differ")

	e := newTestParams()
	e.SetInput(map[int]audprm.Params{0: audprm.New("int", audtps.EntryPrimitive)})
	checkTrue(t, d.IsEqual(e), "same nested inputs must be equal")

	checkTrue(t, !a.IsEqual(audprm.Empty()), "empty must never equal non-empty")
}

// TestParamsClone verifies that Clone is a deep, independent copy of the params.
func TestParamsClone(t *testing.T) {
	a := newTestParams()
	a.SetName("orig")
	a.SetInput(map[int]audprm.Params{0: audprm.New("int", audtps.EntryPrimitive)})

	b := a.Clone()
	checkTrue(t, a.IsEqual(b), "clone must be equal to the original")

	b.SetName("clone")
	b.UpdInput(0, audprm.New("string", audtps.EntryPrimitive))
	checkEqual(t, a.GetName(), "orig")
	checkEqual(t, a.GetInput()[0].GetTypeCode(), audtps.EntryPrimitive)
}

// TestParamsJSONRoundTrip verifies that the params JSON round trip preserves all fields including nested params.
func TestParamsJSONRoundTrip(t *testing.T) {
	p := audprm.New("dbt.T", audtps.EntryCustom)
	p.SetName("a")
	p.SetPackage("go.example.com/x/y")
	p.SetSummary("param a")
	p.SetInput(map[int]audprm.Params{0: audprm.New("int", audtps.EntryPrimitive)})
	p.SetOutput(map[int]audprm.Params{0: audprm.New("error", audtps.EntryCustom)})

	b, err := json.Marshal(p)
	checkNoErr(t, err)

	got := audprm.Empty()
	checkNoErr(t, json.Unmarshal(b, &got))
	checkTrue(t, p.IsEqual(got), "JSON round trip must preserve the params")
	checkEqual(t, got.GetPackage(), "go.example.com/x/y")
}

// TestParamsCBORRoundTrip verifies the params CBOR and binary round trips.
func TestParamsCBORRoundTrip(t *testing.T) {
	p := audprm.New("[]string", audtps.EntryCustom)
	p.SetName("list")
	p.SetOutput(map[int]audprm.Params{0: audprm.New("int", audtps.EntryPrimitive)})

	b, err := cbor.Marshal(p)
	checkNoErr(t, err)

	got := audprm.Empty()
	checkNoErr(t, cbor.Unmarshal(b, &got))
	checkTrue(t, p.IsEqual(got), "CBOR round trip must preserve the params")

	bin, err := p.MarshalBinary()
	checkNoErr(t, err)
	gotB := audprm.Empty()
	checkNoErr(t, gotB.UnmarshalBinary(bin))
	checkTrue(t, p.IsEqual(gotB), "binary round trip must preserve the params")
}

// TestParamsJSONInvalid verifies that a garbage code type is rejected by UnmarshalJSON.
func TestParamsJSONInvalid(t *testing.T) {
	got := audprm.Empty()
	checkErr(t, json.Unmarshal([]byte(`{"code": "garbage"}`), &got))
}

// TestParamsIsEqualBranches verifies the IsEqual branches: code, summary, output keys, nested input keys and unequal values.
func TestParamsIsEqualBranches(t *testing.T) {
	base := func() audprm.Params { return audprm.New("int", audtps.EntryPrimitive) }

	// different code type
	other := base()
	other = audprm.New("int", audtps.EntryCustom)
	checkTrue(t, !base().IsEqual(other), "different code must differ")

	// f with EntryNone code
	noneCode := audprm.New("x", audtps.EntryNone)
	checkTrue(t, !base().IsEqual(noneCode), "EntryNone code must differ")

	// different summary
	s := base()
	s.SetSummary("s")
	checkTrue(t, !base().IsEqual(s), "different summary must differ")

	// different output maps
	o1 := base()
	o1.SetOutput(map[int]audprm.Params{0: audprm.New("error", audtps.EntryCustom)})
	o2 := base()
	o2.SetOutput(map[int]audprm.Params{1: audprm.New("error", audtps.EntryCustom)})
	checkTrue(t, !o1.IsEqual(o2), "different output keys must differ")

	// nested input: missing key, nil vs value, unequal values
	i1 := base()
	i1.SetInput(map[int]audprm.Params{0: audprm.New("int", audtps.EntryPrimitive)})
	i2 := base()
	i2.SetInput(map[int]audprm.Params{1: audprm.New("int", audtps.EntryPrimitive)})
	checkTrue(t, !i1.IsEqual(i2), "different input keys must differ")

	i5 := base()
	i5.SetInput(map[int]audprm.Params{0: audprm.New("string", audtps.EntryPrimitive)})
	checkTrue(t, !i1.IsEqual(i5), "unequal nested inputs must differ")

	// nil nested Params are nil-safe everywhere (D77): see
	// TestParamsNilStoredAccessors and TestParamsNilNestedMarshal below
}

// TestParamsNilStoredAccessors is a regression test for D77: SetInput/SetOutput
// accept nil placeholders, so GetInput/GetOutput/Clone must read them back
// without panicking.
// TestParamsNilStoredAccessors is a regression test for D77: SetInput/SetOutput accept nil placeholders, so GetInput/GetOutput/Clone must read them back without panicking.
func TestParamsNilStoredAccessors(t *testing.T) {
	p := audprm.New("int", audtps.EntryPrimitive)
	p.SetInput(map[int]audprm.Params{0: nil, 1: audprm.New("string", audtps.EntryPrimitive)})
	p.SetOutput(map[int]audprm.Params{0: nil})

	// reading back must not panic and must skip the nil placeholders
	in := p.GetInput()
	checkEqual(t, len(in), 1)
	checkTrue(t, in[1] != nil, "the non-nil input must be present")
	out := p.GetOutput()
	checkEqual(t, len(out), 0)

	// cloning must not panic either, and the clone must stay usable
	c := p.Clone()
	checkNotNil(t, c)
	checkEqual(t, len(c.GetInput()), 1)
	checkEqual(t, len(c.GetOutput()), 0)
	checkEqual(t, c.GetInput()[1].GetTypeString(), "PRIMITIVE: string")
}

// TestParamsNilNestedMarshal verifies that a nil nested param survives a JSON round trip and is read back without panic (D77).
func TestParamsNilNestedMarshal(t *testing.T) {
	p := audprm.New("int", audtps.EntryPrimitive)
	p.SetInput(map[int]audprm.Params{0: nil})

	b, err := json.Marshal(p)
	checkNoErr(t, err)

	got := audprm.Empty()
	checkNoErr(t, json.Unmarshal(b, &got))
	// the decoded entry holds a nil Params placeholder: reading it back
	// through GetInput must not panic (D77)
	checkEqual(t, len(got.GetInput()), 0)
	checkNotNil(t, got.Clone())
}

// TestParamsUnmarshalErrors verifies that malformed JSON/CBOR payloads are rejected by the params unmarshalers.
func TestParamsUnmarshalErrors(t *testing.T) {
	p := audprm.Empty()
	checkErr(t, json.Unmarshal([]byte(`{invalid`), p))
	checkErr(t, json.Unmarshal([]byte(`[1]`), p))
	checkErr(t, cbor.Unmarshal([]byte{0xff}, p))
}

// TestParamsUnmarshalNull verifies that a null payload is rejected and leaves the params unchanged (B13/B24).
func TestParamsUnmarshalNull(t *testing.T) {
	p := audprm.New("int", audtps.EntryPrimitive)
	p.SetName("keep")
	// null is decoded into a nil *Export and rejected
	checkErr(t, json.Unmarshal([]byte(`null`), p))
	checkErr(t, json.Unmarshal([]byte(`{invalid`), p))
	// the failed unmarshal must not have mutated the params
	checkEqual(t, p.GetName(), "keep")
	checkEqual(t, p.GetTypeString(), "PRIMITIVE: int")
	checkTrue(t, !p.IsEmpty(), "params must stay non-empty after a failed unmarshal")
}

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

package mod_test

import (
	"encoding/json"
	"testing"

	"github.com/fxamacker/cbor/v2"
	audids "github.com/nabbar/auditor/pkg/data/id"
	audmod "github.com/nabbar/auditor/pkg/data/mod"
	audrep "github.com/nabbar/auditor/pkg/data/reports"
	audsts "github.com/nabbar/auditor/pkg/data/status"
)

// TestModNew verifies New with a go.mod file: id, paths, not vendor, not empty.
func TestModNew(t *testing.T) {
	m := audmod.New("go.example.com/m", "go.mod")
	checkNotNil(t, m)

	checkEqual(t, m.GetMod(), "go.example.com/m")
	checkEqual(t, m.GetFile(), "go.mod")
	checkEqual(t, m.GetID(), audids.GenID("go.example.com/m"))
	checkTrue(t, !m.IsVendor(), "module with a file is not vendor")
	checkTrue(t, !m.IsEmpty(), "initialized module must not be empty")
}

// TestModNewVendor verifies that a module without a go.mod file path is vendor.
func TestModNewVendor(t *testing.T) {
	m := audmod.New("go.example.com/dep", "")
	checkNotNil(t, m)
	checkTrue(t, m.IsVendor(), "module without file is vendor")
}

// TestModNewInvalid verifies that empty, "." and ".." module paths are rejected with nil.
func TestModNewInvalid(t *testing.T) {
	checkNil(t, audmod.New("", "go.mod"))
	checkNil(t, audmod.New("..", "go.mod"))
	checkNil(t, audmod.New(".", "go.mod"))
}

// TestModEmpty verifies Empty: non-nil, IsEmpty true, zero id.
func TestModEmpty(t *testing.T) {
	m := audmod.Empty()
	checkNotNil(t, m)
	checkTrue(t, m.IsEmpty(), "Empty() must be empty")
	checkEqual(t, m.GetID(), audids.ID(0))
}

// TestCleanPath verifies CleanPath on file paths, module roots, go.mod alone, empty, ".", ".." and "./"-prefixed inputs.
func TestCleanPath(t *testing.T) {
	cases := []struct {
		in   string
		path string
		file string
	}{
		{"a/b/c.go", "a/b", "c.go"},
		{"a/b/GO.MOD", "a/b", "GO.MOD"},
		{"a/b", "a/b", ""},
		{"go.mod", "", "go.mod"},
		{"", "", ""},
		{".", "", ""},
		{"..", "", ""},
		{"./a/b/c.go", "a/b", "c.go"},
	}
	for _, c := range cases {
		p, f := audmod.CleanPath(c.in)
		checkEqual(t, p, c.path)
		checkEqual(t, f, c.file)
	}
}

// TestHasModule verifies HasModule segment-boundary matching (B11): a prefix without separator does not match.
func TestHasModule(t *testing.T) {
	checkTrue(t, audmod.HasModule("a/b", "a/b"), "same path is in module")
	checkTrue(t, audmod.HasModule("a/b", "a/b/c/d.go"), "sub path is in module")
	checkTrue(t, !audmod.HasModule("a/b", "a/bc"), "prefix without separator is not in module")
	checkTrue(t, !audmod.HasModule("a/b", "x/y"), "unrelated path is not in module")
	checkTrue(t, !audmod.HasModule("", "a/b"), "empty module matches nothing")
}

// TestGetPackage verifies GetPackage suffix/file extraction plus module-root, outside and empty-module cases.
func TestGetPackage(t *testing.T) {
	p, f, ok := audmod.GetPackage("a/b", "a/b/c/d.go")
	checkTrue(t, ok, "sub path must be valid")
	checkEqual(t, p, "c")
	checkEqual(t, f, "d.go")

	p, f, ok = audmod.GetPackage("a/b", "a/b")
	checkTrue(t, ok, "module root is valid")
	checkEqual(t, p, "")

	_, _, ok = audmod.GetPackage("a/b", "x/y")
	checkTrue(t, !ok, "outside path must be invalid")

	_, _, ok = audmod.GetPackage("", "a/b")
	checkTrue(t, !ok, "empty module must be invalid")
}

// TestModGetPkg verifies the module GetPkg resolution inside and outside the module path.
func TestModGetPkg(t *testing.T) {
	m := audmod.New("go.example.com/m", "go.mod")
	checkNotNil(t, m)

	p, f, ok := m.GetPkg("go.example.com/m/sub/file.go")
	checkTrue(t, ok, "path inside the module must resolve")
	checkEqual(t, p, "sub")
	checkEqual(t, f, "file.go")

	_, _, ok = m.GetPkg("go.example.com/other/file.go")
	checkTrue(t, !ok, "path outside the module must not resolve")
}

// TestModSetters verifies SetMod, SetFile (clearing the file makes the module vendor) and language management.
func TestModSetters(t *testing.T) {
	m := audmod.New("go.example.com/m", "go.mod")
	checkNotNil(t, m)

	m.SetMod("go.example.com/renamed")
	checkEqual(t, m.GetMod(), "go.example.com/renamed")

	m.SetFile("")
	checkTrue(t, m.IsVendor(), "clearing the file makes the module vendor")

	m.SetLang([]string{"go"})
	checkEqual(t, len(m.GetLang()), 1)
	m.AddLang("go", "golang")
	checkEqual(t, len(m.GetLang()), 2)
}

// TestModStatus verifies status bit set/unset/get and the SetStatusNone reset on a module.
func TestModStatus(t *testing.T) {
	m := audmod.New("go.example.com/m", "go.mod")
	checkNotNil(t, m)

	checkTrue(t, m.IsStatusNone(), "new module must be None")

	m.SetStatusParsed()
	checkTrue(t, m.IsStatusParsed(), "Parsed bit must be set")
	m.SetStatusVendor()
	checkTrue(t, m.IsStatusVendor(), "Vendor bit must be set")

	m.UnSetStatusParsed()
	checkTrue(t, !m.IsStatusParsed(), "Parsed bit must be cleared")
	checkTrue(t, m.IsStatusVendor(), "Vendor bit must remain")

	m.SetStatus(audsts.Audited2 | audsts.Outdated)
	checkEqual(t, m.GetStatus(), audsts.Audited2|audsts.Outdated)
	checkTrue(t, m.IsStatusAudited2() && m.IsStatusOutdated(), "status bits must be readable")

	m.SetStatusNone()
	checkTrue(t, m.IsStatusNone(), "SetStatusNone must reset all bits")
}

// TestModSummaryAndReports verifies summary and report add/get/list/delete on a module.
func TestModSummaryAndReports(t *testing.T) {
	m := audmod.New("go.example.com/m", "go.mod")
	checkNotNil(t, m)

	m.SetSummary("my module")
	checkEqual(t, m.GetSummary(), "my module")

	m.SetReports(audrep.Report{Name: "R1", Content: "c1", Status: audsts.Parsed})
	m.SetReports(audrep.Report{Name: "R2", Content: "c2"})
	checkEqual(t, len(m.LstReports()), 2)
	checkEqual(t, m.GetReports("R1").Content, "c1")

	m.DelReports("R1")
	checkEqual(t, len(m.LstReports()), 1)
	m.DelReports("")
	checkEqual(t, len(m.LstReports()), 0)
}

// TestModIsEqualAndMerge verifies IsEqual identity cases and Merge (OR of status bits, merged summary and languages).
func TestModIsEqualAndMerge(t *testing.T) {
	a := audmod.New("go.example.com/m", "go.mod")
	b := audmod.New("go.example.com/m", "go.mod")
	c := audmod.New("go.example.com/other", "go.mod")
	checkNotNil(t, a)
	checkNotNil(t, b)
	checkNotNil(t, c)

	checkTrue(t, a.IsEqual(b), "same module path must be equal")
	checkTrue(t, !a.IsEqual(c), "different module path must differ")
	checkTrue(t, !a.IsEqual(audmod.Empty()), "empty must never equal non-empty")

	checkTrue(t, !a.Merge("wrong type"), "Merge with wrong type must return false")

	b.SetSummary("merged summary")
	b.SetStatusParsed()
	b.AddLang("go")
	checkTrue(t, a.Merge(b), "Merge of same module must succeed")
	checkEqual(t, a.GetSummary(), "merged summary")
	checkTrue(t, a.IsStatusParsed(), "Merge must OR the status bits")
	checkEqual(t, len(a.GetLang()), 1)
}

// TestModJSONRoundTrip verifies the module JSON round trip with a non-None status (D16).
func TestModJSONRoundTrip(t *testing.T) {
	m := audmod.New("go.example.com/m", "go.mod")
	checkNotNil(t, m)
	m.SetSummary("sum")
	m.SetStatusParsed()
	m.AddLang("go")

	p, err := json.Marshal(m)
	checkNoErr(t, err)

	got := audmod.Empty()
	checkNoErr(t, json.Unmarshal(p, &got))
	checkTrue(t, m.IsEqual(got), "JSON round trip must preserve the module")
	checkEqual(t, got.GetSummary(), "sum")
	checkTrue(t, got.IsStatusParsed(), "JSON round trip must preserve the status")
}

// TestModCBORRoundTrip verifies the module CBOR and binary round trips, including the vendor flag.
func TestModCBORRoundTrip(t *testing.T) {
	m := audmod.New("go.example.com/dep", "")
	checkNotNil(t, m)
	m.SetStatusVendor()

	p, err := cbor.Marshal(m)
	checkNoErr(t, err)

	got := audmod.Empty()
	checkNoErr(t, cbor.Unmarshal(p, &got))
	checkTrue(t, m.IsEqual(got), "CBOR round trip must preserve the module")
	checkTrue(t, got.IsVendor(), "CBOR round trip must preserve the vendor flag")

	b, err := m.MarshalBinary()
	checkNoErr(t, err)
	gotB := audmod.Empty()
	checkNoErr(t, gotB.UnmarshalBinary(b))
	checkTrue(t, m.IsEqual(gotB), "binary round trip must preserve the module")
}

// TestModStatusSweep exercises every status setter/unsetter/is-getter.
func TestModStatusSweep(t *testing.T) {
	m := audmod.New("go.example.com/sweep", "go.mod")
	checkNotNil(t, m)

	m.SetStatus(audsts.Parsed | audsts.Vendor)
	checkEqual(t, m.GetStatus(), audsts.Parsed|audsts.Vendor)

	m.SetStatusNone()
	checkTrue(t, m.IsStatusNone(), "after SetStatusNone")

	steps := []struct {
		name  string
		set   func()
		unset func()
		is    func() bool
	}{
		{"Parsed", m.SetStatusParsed, m.UnSetStatusParsed, m.IsStatusParsed},
		{"Vendor", m.SetStatusVendor, m.UnSetStatusVendor, m.IsStatusVendor},
		{"Analyzed", m.SetStatusAnalyzed, m.UnSetStatusAnalyzed, m.IsStatusAnalyzed},
		{"Audited1", m.SetStatusAudited1, m.UnSetStatusAudited1, m.IsStatusAudited1},
		{"Audited2", m.SetStatusAudited2, m.UnSetStatusAudited2, m.IsStatusAudited2},
		{"Audited3", m.SetStatusAudited3, m.UnSetStatusAudited3, m.IsStatusAudited3},
		{"Audited4", m.SetStatusAudited4, m.UnSetStatusAudited4, m.IsStatusAudited4},
		{"Outdated", m.SetStatusOutdated, m.UnSetStatusOutdated, m.IsStatusOutdated},
	}
	for _, s := range steps {
		s.set()
		checkTrue(t, s.is(), s.name+" must be set")
		s.unset()
		checkTrue(t, !s.is(), s.name+" must be unset")
	}
}

// TestModGetParentId verifies that a module is a root element: GetParentId is zero.
func TestModGetParentId(t *testing.T) {
	m := audmod.New("go.example.com/parent", "go.mod")
	checkNotNil(t, m)
	// a module is a root element: no parent
	checkEqual(t, m.GetParentId(), 0)
}

// TestModUnmarshalErrors verifies that malformed payloads are rejected by the module unmarshalers.
func TestModUnmarshalErrors(t *testing.T) {
	m := audmod.Empty()
	checkErr(t, json.Unmarshal([]byte(`123`), m))
	checkErr(t, json.Unmarshal([]byte(`"str"`), m))
	checkErr(t, cbor.Unmarshal([]byte{0xff}, m))
}

// TestModUnmarshalNull verifies that a JSON null payload is rejected and leaves the module unchanged (B13).
func TestModUnmarshalNull(t *testing.T) {
	m := audmod.New("go.example.com/null", "go.mod")
	checkNotNil(t, m)
	// JSON null is forwarded to UnmarshalJSON, which decodes it into a nil
	// *Export and rejects it through unmarshallApply
	checkErr(t, json.Unmarshal([]byte(`null`), m))
	checkEqual(t, m.GetMod(), "go.example.com/null")
}

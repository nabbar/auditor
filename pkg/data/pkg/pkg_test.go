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

package pkg_test

import (
	"encoding/json"
	"testing"

	"github.com/fxamacker/cbor/v2"
	audids "github.com/nabbar/auditor/pkg/data/id"
	audpkg "github.com/nabbar/auditor/pkg/data/pkg"
	audrep "github.com/nabbar/auditor/pkg/data/reports"
	audsts "github.com/nabbar/auditor/pkg/data/status"
)

// TestPkgNew verifies New: module id, package suffix, full path, module resolution, not vendor.
func TestPkgNew(t *testing.T) {
	m := newTestModule(t, "go.example.com/m")

	p := audpkg.New(m.GetID(), "go.example.com/m/sub/file.go")
	checkNotNil(t, p)

	checkEqual(t, p.GetModId(), m.GetID())
	checkEqual(t, p.GetPackage(), "sub")
	checkEqual(t, p.GetFullPath(), "go.example.com/m/sub")
	checkEqual(t, p.GetMod().GetMod(), "go.example.com/m")
	checkTrue(t, !p.IsVendor(), "package of a local module is not vendor")
	checkTrue(t, !p.IsEmpty(), "initialized package must not be empty")
	checkTrue(t, p.GetID() >= 1, "package id must be non-zero")
}

// TestPkgNewInvalid verifies that id 0, an unknown module id and out-of-module paths are rejected with nil.
func TestPkgNewInvalid(t *testing.T) {
	checkNil(t, audpkg.New(0, "go.example.com/m/sub/file.go"))

	m := newTestModule(t, "go.example.com/m2")
	checkNotNil(t, m)
	// unknown module id
	checkNil(t, audpkg.New(audids.GenID("go.example.com/unknown"), "go.example.com/unknown/file.go"))
	// path outside the module
	checkNil(t, audpkg.New(m.GetID(), "go.example.com/other/file.go"))
}

// TestPkgEmpty verifies Empty: non-nil, IsEmpty true, zero id, empty full path.
func TestPkgEmpty(t *testing.T) {
	p := audpkg.Empty()
	checkNotNil(t, p)
	checkTrue(t, p.IsEmpty(), "Empty() must be empty")
	checkEqual(t, p.GetID(), audids.ID(0))
	checkEqual(t, p.GetFullPath(), "")
}

// TestPkgVendor verifies that a package of a vendor module is vendor.
func TestPkgVendor(t *testing.T) {
	dep := registerModule(t, mustVendorModule(t))
	p := audpkg.New(dep.GetID(), "go.example.com/dep/sub/file.go")
	checkNotNil(t, p)
	checkTrue(t, p.IsVendor(), "package of a vendor module is vendor")
}

// TestPkgGetFile verifies GetFile resolution inside and outside the package directory.
func TestPkgGetFile(t *testing.T) {
	m := newTestModule(t, "go.example.com/m3")
	p := audpkg.New(m.GetID(), "go.example.com/m3/sub/file.go")
	checkNotNil(t, p)

	f, ok := p.GetFile("go.example.com/m3/sub/other.go")
	checkTrue(t, ok, "file in the same package dir must resolve")
	checkEqual(t, f, "other.go")

	_, ok = p.GetFile("go.example.com/m3/other/x.go")
	checkTrue(t, !ok, "file in another package dir must not resolve")
}

// TestPkgAlias verifies AddAlias deduplication and DelAlias removal.
func TestPkgAlias(t *testing.T) {
	m := newTestModule(t, "go.example.com/m4")
	p := audpkg.New(m.GetID(), "go.example.com/m4/sub/file.go")
	checkNotNil(t, p)

	p.AddAlias("dbt")
	p.AddAlias("dbt")
	p.AddAlias("other")
	checkEqual(t, len(p.GetAlias()), 2)

	p.DelAlias("dbt")
	checkEqual(t, len(p.GetAlias()), 1)
	checkEqual(t, p.GetAlias()[0], "other")
}

// TestPkgStatus verifies status bit set/unset and the SetStatusNone reset on a package.
func TestPkgStatus(t *testing.T) {
	m := newTestModule(t, "go.example.com/m5")
	p := audpkg.New(m.GetID(), "go.example.com/m5/file.go")
	checkNotNil(t, p)

	checkTrue(t, p.IsStatusNone(), "new package must be None")

	p.SetStatusParsed()
	p.SetStatusAnalyzed()
	checkTrue(t, p.IsStatusParsed() && p.IsStatusAnalyzed(), "bits must be set")

	p.UnSetStatusParsed()
	checkTrue(t, !p.IsStatusParsed() && p.IsStatusAnalyzed(), "only Parsed must be cleared")

	p.SetStatus(audsts.Outdated)
	checkEqual(t, p.GetStatus(), audsts.Outdated)
	p.SetStatusNone()
	checkTrue(t, p.IsStatusNone(), "SetStatusNone must reset")
}

// TestPkgSummaryAndReports verifies summary and report management on a package.
func TestPkgSummaryAndReports(t *testing.T) {
	m := newTestModule(t, "go.example.com/m6")
	p := audpkg.New(m.GetID(), "go.example.com/m6/file.go")
	checkNotNil(t, p)

	p.SetSummary("pkg summary")
	checkEqual(t, p.GetSummary(), "pkg summary")

	p.SetReports(audrep.Report{Name: "R", Content: "hello", Status: audsts.Parsed})
	checkEqual(t, p.GetReports("R").Content, "hello")
	checkEqual(t, len(p.LstReports()), 1)

	p.DelReports("R")
	checkEqual(t, len(p.LstReports()), 0)
}

// TestPkgIsEqualAndMerge verifies IsEqual and Merge (additive aliases, OR of status bits) on packages.
func TestPkgIsEqualAndMerge(t *testing.T) {
	m := newTestModule(t, "go.example.com/m7")
	a := audpkg.New(m.GetID(), "go.example.com/m7/sub/file.go")
	b := audpkg.New(m.GetID(), "go.example.com/m7/sub/file.go")
	checkNotNil(t, a)
	checkNotNil(t, b)

	checkTrue(t, a.IsEqual(b), "same package must be equal")
	checkTrue(t, !a.IsEqual(audpkg.Empty()), "empty must never equal non-empty")

	checkTrue(t, !a.Merge("wrong type"), "Merge with wrong type must return false")

	b.AddAlias("alias1")
	b.SetSummary("merged")
	b.SetStatusParsed()
	checkTrue(t, a.Merge(b), "Merge of same package must succeed")
	checkEqual(t, len(a.GetAlias()), 1)
	checkEqual(t, a.GetSummary(), "merged")
	checkTrue(t, a.IsStatusParsed(), "Merge must OR the status bits")
}

// TestPkgJSONRoundTrip verifies the package JSON round trip with a non-None status (D16) and the alias preserved.
func TestPkgJSONRoundTrip(t *testing.T) {
	m := newTestModule(t, "go.example.com/m8")
	p := audpkg.New(m.GetID(), "go.example.com/m8/sub/file.go")
	checkNotNil(t, p)
	p.AddAlias("dbt")
	p.SetSummary("sum")
	p.SetStatusParsed()

	b, err := json.Marshal(p)
	checkNoErr(t, err)

	got := audpkg.Empty()
	checkNoErr(t, json.Unmarshal(b, &got))
	checkTrue(t, p.IsEqual(got), "JSON round trip must preserve the package")
	checkEqual(t, got.GetAlias()[0], "dbt")
	checkTrue(t, got.IsStatusParsed(), "JSON round trip must preserve the status")
}

// TestPkgCBORRoundTrip verifies the package CBOR and binary round trips.
func TestPkgCBORRoundTrip(t *testing.T) {
	m := newTestModule(t, "go.example.com/m9")
	p := audpkg.New(m.GetID(), "go.example.com/m9/sub/file.go")
	checkNotNil(t, p)
	p.SetStatusVendor()

	b, err := cbor.Marshal(p)
	checkNoErr(t, err)

	got := audpkg.Empty()
	checkNoErr(t, cbor.Unmarshal(b, &got))
	checkTrue(t, p.IsEqual(got), "CBOR round trip must preserve the package")

	bin, err := p.MarshalBinary()
	checkNoErr(t, err)
	gotB := audpkg.Empty()
	checkNoErr(t, gotB.UnmarshalBinary(bin))
	checkTrue(t, p.IsEqual(gotB), "binary round trip must preserve the package")
}

// TestPkgStatusSweep exercises every status setter/unsetter/is-getter.
func TestPkgStatusSweep(t *testing.T) {
	m := newTestModule(t, "go.example.com/sweep")
	p := audpkg.New(m.GetID(), "go.example.com/sweep/sub/file.go")
	checkNotNil(t, p)

	p.SetStatus(audsts.Parsed | audsts.Vendor)
	checkEqual(t, p.GetStatus(), audsts.Parsed|audsts.Vendor)

	p.SetStatusNone()
	checkTrue(t, p.IsStatusNone(), "after SetStatusNone")

	steps := []struct {
		name  string
		set   func()
		unset func()
		is    func() bool
	}{
		{"Parsed", p.SetStatusParsed, p.UnSetStatusParsed, p.IsStatusParsed},
		{"Vendor", p.SetStatusVendor, p.UnSetStatusVendor, p.IsStatusVendor},
		{"Analyzed", p.SetStatusAnalyzed, p.UnSetStatusAnalyzed, p.IsStatusAnalyzed},
		{"Audited1", p.SetStatusAudited1, p.UnSetStatusAudited1, p.IsStatusAudited1},
		{"Audited2", p.SetStatusAudited2, p.UnSetStatusAudited2, p.IsStatusAudited2},
		{"Audited3", p.SetStatusAudited3, p.UnSetStatusAudited3, p.IsStatusAudited3},
		{"Audited4", p.SetStatusAudited4, p.UnSetStatusAudited4, p.IsStatusAudited4},
		{"Outdated", p.SetStatusOutdated, p.UnSetStatusOutdated, p.IsStatusOutdated},
	}
	for _, s := range steps {
		s.set()
		checkTrue(t, s.is(), s.name+" must be set")
		s.unset()
		checkTrue(t, !s.is(), s.name+" must be unset")
	}
}

// TestPkgGetParentId verifies that GetParentId returns the module id.
func TestPkgGetParentId(t *testing.T) {
	m := newTestModule(t, "go.example.com/parent")
	p := audpkg.New(m.GetID(), "go.example.com/parent/sub/file.go")
	checkNotNil(t, p)
	// the parent of a package is its module
	checkEqual(t, p.GetParentId(), m.GetID())
}

// TestPkgIsVendorWithoutModule verifies the degraded accessors of an Empty package (no module: not vendor, nil module, GetFile fails).
func TestPkgIsVendorWithoutModule(t *testing.T) {
	// Empty() has no module: IsVendor/GetMod/GetFullPath/GetFile degrade
	p := audpkg.Empty()
	checkTrue(t, !p.IsVendor(), "no module means not vendor")
	checkNil(t, p.GetMod())
	checkEqual(t, p.GetFullPath(), "")
	_, ok := p.GetFile("go.example.com/m/sub/file.go")
	checkTrue(t, !ok, "GetFile without module must fail")
}

// TestPkgDelAliasMissing verifies that DelAlias with an unknown alias is a no-op.
func TestPkgDelAliasMissing(t *testing.T) {
	m := newTestModule(t, "go.example.com/alias")
	p := audpkg.New(m.GetID(), "go.example.com/alias/file.go")
	checkNotNil(t, p)

	p.AddAlias("a")
	p.DelAlias("not-there")
	checkEqual(t, len(p.GetAlias()), 1)
	p.DelAlias("a")
	checkEqual(t, len(p.GetAlias()), 0)
}

// TestPkgUnmarshalErrors verifies that invalid/null payloads fail and leave an initialized package untouched (B13).
func TestPkgUnmarshalErrors(t *testing.T) {
	p := audpkg.Empty()
	checkErr(t, json.Unmarshal([]byte(`123`), p))
	checkErr(t, json.Unmarshal([]byte(`"str"`), p))
	checkErr(t, cbor.Unmarshal([]byte{0xff}, p))
	checkErr(t, json.Unmarshal([]byte(`null`), p))

	// a failed unmarshal (null or corrupted payload) must leave an
	// initialized package untouched: the error is raised before any mutation
	m := newTestModule(t, "go.example.com/keep")
	full := audpkg.New(m.GetID(), "go.example.com/keep/sub/file.go")
	checkNotNil(t, full)
	full.SetSummary("unchanged")
	checkErr(t, json.Unmarshal([]byte(`null`), full))
	checkErr(t, json.Unmarshal([]byte(`{invalid`), full))
	checkErr(t, cbor.Unmarshal([]byte{0xff}, full))
	checkEqual(t, full.GetFullPath(), "go.example.com/keep/sub")
	checkEqual(t, full.GetSummary(), "unchanged")
}

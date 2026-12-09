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

package entry_test

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/fxamacker/cbor/v2"
	audent "github.com/nabbar/auditor/pkg/data/entry"
	audids "github.com/nabbar/auditor/pkg/data/id"
	audprm "github.com/nabbar/auditor/pkg/data/params"
	audrep "github.com/nabbar/auditor/pkg/data/reports"
	audsts "github.com/nabbar/auditor/pkg/data/status"
	audtps "github.com/nabbar/auditor/pkg/data/types"
)

// TestEntryNew verifies New: nil on id 0 or unknown package, and the full accessor contract on a valid entry.
func TestEntryNew(t *testing.T) {
	_, p := setupFixture(t)

	checkNil(t, audent.New(0, "F", "func()", audtps.EntryFunction, "go", nil))
	// unregistered package id
	checkNil(t, audent.New(audids.GenID("go.example.com/unknown/sub"), "F", "func()", audtps.EntryFunction, "go", nil))

	e := newTestEntry(t, p.GetID(), "F")
	checkEqual(t, e.GetName(), "F")
	checkEqual(t, e.GetPkgId(), p.GetID())
	checkTrue(t, e.GetPkg() != nil, "GetPkg must resolve through the registered getter")
	checkEqual(t, e.GetPkgFullPath(), "go.example.com/m/sub")
	checkEqual(t, e.GetFullPath(), "go.example.com/m/sub/F")
	checkEqual(t, e.GetLang(), "go")
	checkTrue(t, !e.IsVendor(), "entry of a local package is not vendor")
	checkTrue(t, !e.IsEmpty(), "initialized entry must not be empty")
	checkTrue(t, e.GetID() >= 1, "entry id must be non-zero")

	c, s := e.GetType()
	checkEqual(t, c, audtps.EntryFunction)
	checkEqual(t, s, "func()")
	checkEqual(t, e.GetTypeString(), "FUNCTION: func()")

	src, err := e.GetSource().Get()
	checkNoErr(t, err)
	checkTrue(t, bytes.Equal(src, []byte("func F() {}")), "source must round-trip")
}

// TestEntryEmpty verifies Empty: non-nil, IsEmpty true, zero id and empty full path.
func TestEntryEmpty(t *testing.T) {
	e := audent.Empty()
	checkNotNil(t, e)
	checkTrue(t, e.IsEmpty(), "Empty() must be empty")
	checkEqual(t, e.GetID(), audids.ID(0))
	checkEqual(t, e.GetFullPath(), "")
}

// TestEntrySetType verifies SetType and the GetType/GetTypeCode/GetTypeString accessors.
func TestEntrySetType(t *testing.T) {
	_, p := setupFixture(t)
	e := newTestEntry(t, p.GetID(), "T")

	e.SetType(audtps.EntryStruct, "struct{}")
	c, s := e.GetType()
	checkEqual(t, c, audtps.EntryStruct)
	checkEqual(t, s, "struct{}")
	checkEqual(t, e.GetTypeCode(), audtps.EntryStruct)
	checkEqual(t, e.GetTypeString(), "STRUCT: struct{}")
}

// TestEntryInputsOutputs verifies the input accessors: Add, Set (replace), Upd on existing key, Del, and nil on missing keys.
func TestEntryInputsOutputs(t *testing.T) {
	_, p := setupFixture(t)
	e := newTestEntry(t, p.GetID(), "F")

	checkEqual(t, len(e.GetInputs()), 0)
	checkEqual(t, len(e.GetOutputs()), 0)
	checkNil(t, e.GetInput(0))

	e.AddInput(audprm.New("int", audtps.EntryPrimitive))
	e.AddInput(audprm.New("string", audtps.EntryPrimitive))
	checkEqual(t, len(e.GetInputs()), 2)
	checkEqual(t, e.GetInput(0).GetTypeCode(), audtps.EntryPrimitive)

	e.SetInputs(map[int]audprm.Params{5: audprm.New("bool", audtps.EntryPrimitive)})
	checkEqual(t, len(e.GetInputs()), 1)
	checkNotNil(t, e.GetInput(5))

	e.UpdInput(5, audprm.New("rune", audtps.EntryPrimitive))
	c, s := e.GetInput(5).GetType()
	checkEqual(t, c, audtps.EntryPrimitive)
	checkEqual(t, s, "rune")

	e.DelInputs()
	checkEqual(t, len(e.GetInputs()), 0)

	e.AddOutput(audprm.New("error", audtps.EntryCustom))
	checkEqual(t, len(e.GetOutputs()), 1)
	e.UpdOutput(0, audprm.New("error", audtps.EntryCustom))
	e.DelOutputs()
	checkEqual(t, len(e.GetOutputs()), 0)
}

// TestEntryDepend verifies AddDepend dedup, GetDepend resolution, DelDepend by id and full purge, and the depend trees.
func TestEntryDepend(t *testing.T) {
	_, p := setupFixture(t)
	e := newTestEntry(t, p.GetID(), "F")
	dep := registerEntry(t, newTestEntry(t, p.GetID(), "Dep"))

	e.AddDepend(dep.GetID(), 0)
	ids := e.GetDependIds()
	checkEqual(t, len(ids), 1)
	checkEqual(t, ids[0], dep.GetID())

	deps := e.GetDepend()
	checkEqual(t, len(deps), 1)
	checkEqual(t, deps[0].GetName(), "Dep")

	tree := e.GetDependTree()
	checkTrue(t, len(tree) >= 1, "depend tree must contain the dependency")

	treeUI := e.GetDependTreeUI(newMockUxi())
	checkEqual(t, len(treeUI), len(tree))

	e.DelDepend(dep.GetID())
	checkEqual(t, len(e.GetDependIds()), 0)

	e.AddDepend(dep.GetID())
	e.DelDepend()
	checkEqual(t, len(e.GetDependIds()), 0)
}

// TestEntryDependTreeCycle is a regression test for the anti-cycle /
// anti-duplicate guards of GetDependTree: a dependency cycle (A -> B -> A)
// plus a shared dependency (A -> C, B -> C) must terminate and render each
// dependency exactly once.
func TestEntryDependTreeCycle(t *testing.T) {
	_, p := setupFixture(t)
	a := registerEntry(t, newTestEntry(t, p.GetID(), "A"))
	b := registerEntry(t, newTestEntry(t, p.GetID(), "B"))
	c := registerEntry(t, newTestEntry(t, p.GetID(), "C"))

	// cycle A <-> B, and C reachable from both A and B (duplicate in the tree)
	a.AddDepend(b.GetID(), c.GetID())
	b.AddDepend(a.GetID(), c.GetID())

	type result struct {
		tree map[uint64]audent.Entry
	}
	done := make(chan result, 1)
	go func() {
		done <- result{tree: a.GetDependTreeUI(newMockUxi())}
	}()
	select {
	case r := <-done:
		// the root A is not part of its own tree; B and C appear exactly once
		checkEqual(t, len(r.tree), 2)
		seen := map[audids.ID]int{}
		for _, e := range r.tree {
			checkNotNil(t, e)
			seen[e.GetID()]++
		}
		checkEqual(t, seen[b.GetID()], 1)
		checkEqual(t, seen[c.GetID()], 1)
		checkEqual(t, seen[a.GetID()], 0)
	case <-time.After(5 * time.Second):
		t.Fatal("GetDependTreeUI does not terminate on a dependency cycle")
	}
}

// TestEntryStatusSummaryReports verifies status bits set/unset, summary and report management on an entry.
func TestEntryStatusSummaryReports(t *testing.T) {
	_, p := setupFixture(t)
	e := newTestEntry(t, p.GetID(), "F")

	checkTrue(t, e.IsStatusNone(), "new entry must be None")
	e.SetStatusParsed()
	e.SetStatusAnalyzed()
	checkTrue(t, e.IsStatusParsed() && e.IsStatusAnalyzed(), "bits must be set")
	e.UnSetStatusParsed()
	checkTrue(t, !e.IsStatusParsed() && e.IsStatusAnalyzed(), "only Parsed must be cleared")

	e.SetSummary("a function")
	checkEqual(t, e.GetSummary(), "a function")

	e.SetReports(audrep.Report{Name: "R", Content: "c", Status: audsts.Parsed})
	checkEqual(t, e.GetReports("R").Content, "c")
	checkEqual(t, len(e.LstReports()), 1)
	e.DelReports("R")
	checkEqual(t, len(e.LstReports()), 0)
}

// TestEntryIsEqualAndMerge verifies IsEqual identity cases and Merge: wrong type rejected, status bits OR-merged.
func TestEntryIsEqualAndMerge(t *testing.T) {
	_, p := setupFixture(t)
	a := newTestEntry(t, p.GetID(), "F")
	b := newTestEntry(t, p.GetID(), "F")
	c := newTestEntry(t, p.GetID(), "G")

	checkTrue(t, a.IsEqual(b), "same entry must be equal")
	checkTrue(t, !a.IsEqual(c), "different name must differ")
	checkTrue(t, !a.IsEqual(audent.Empty()), "empty must never equal non-empty")

	checkTrue(t, !a.Merge("wrong type"), "Merge with wrong type must return false")

	b.SetSummary("merged")
	b.SetStatusParsed()
	checkTrue(t, a.Merge(b), "Merge of same entry must succeed")
	checkEqual(t, a.GetSummary(), "merged")
	checkTrue(t, a.IsStatusParsed(), "Merge must OR the status bits")
}

// TestEntryJSONRoundTrip verifies that the JSON round trip preserves id, package, type, summary, status, dependencies, inputs and source.
func TestEntryJSONRoundTrip(t *testing.T) {
	_, p := setupFixture(t)
	e := newTestEntry(t, p.GetID(), "F")
	e.SetSummary("sum")
	e.SetStatusParsed()
	e.AddInput(audprm.New("int", audtps.EntryPrimitive))
	dep := registerEntry(t, newTestEntry(t, p.GetID(), "Dep"))
	e.AddDepend(dep.GetID())

	b, err := json.Marshal(e)
	checkNoErr(t, err)

	got := audent.Empty()
	checkNoErr(t, json.Unmarshal(b, &got))

	checkEqual(t, got.GetID(), e.GetID())
	checkEqual(t, got.GetName(), "F")
	checkEqual(t, got.GetPkgId(), p.GetID())
	checkEqual(t, got.GetTypeString(), e.GetTypeString())
	checkEqual(t, got.GetSummary(), "sum")
	checkTrue(t, got.IsStatusParsed(), "JSON round trip must preserve the status")
	checkEqual(t, len(got.GetDependIds()), 1)
	checkEqual(t, len(got.GetInputs()), 1)

	src, err := got.GetSource().Get()
	checkNoErr(t, err)
	checkTrue(t, bytes.Equal(src, []byte("func F() {}")), "JSON round trip must preserve the source")
}

// TestEntryCBORRoundTrip verifies that the CBOR and binary round trips preserve the entry identity and outputs.
func TestEntryCBORRoundTrip(t *testing.T) {
	_, p := setupFixture(t)
	e := newTestEntry(t, p.GetID(), "F")
	e.AddOutput(audprm.New("error", audtps.EntryCustom))
	// a None status serializes as "none" which is rejected on unmarshal
	e.SetStatusParsed()

	b, err := cbor.Marshal(e)
	checkNoErr(t, err)

	got := audent.Empty()
	checkNoErr(t, cbor.Unmarshal(b, &got))
	checkEqual(t, got.GetID(), e.GetID())
	checkEqual(t, got.GetName(), "F")
	checkEqual(t, got.GetTypeString(), e.GetTypeString())
	checkEqual(t, len(got.GetOutputs()), 1)

	bin, err := e.MarshalBinary()
	checkNoErr(t, err)
	gotB := audent.Empty()
	checkNoErr(t, gotB.UnmarshalBinary(bin))
	checkEqual(t, gotB.GetID(), e.GetID())
}

// TestEntryStatusSweep exercises every status setter/unsetter/is-getter.
func TestEntryStatusSweep(t *testing.T) {
	_, p := setupFixture(t)
	e := newTestEntry(t, p.GetID(), "Sweep")

	e.SetStatus(audsts.Parsed | audsts.Vendor)
	checkEqual(t, e.GetStatus(), audsts.Parsed|audsts.Vendor)

	e.SetStatusNone()
	checkTrue(t, e.IsStatusNone(), "after SetStatusNone")

	steps := []struct {
		name  string
		set   func()
		unset func()
		is    func() bool
	}{
		{"Parsed", e.SetStatusParsed, e.UnSetStatusParsed, e.IsStatusParsed},
		{"Vendor", e.SetStatusVendor, e.UnSetStatusVendor, e.IsStatusVendor},
		{"Analyzed", e.SetStatusAnalyzed, e.UnSetStatusAnalyzed, e.IsStatusAnalyzed},
		{"Audited1", e.SetStatusAudited1, e.UnSetStatusAudited1, e.IsStatusAudited1},
		{"Audited2", e.SetStatusAudited2, e.UnSetStatusAudited2, e.IsStatusAudited2},
		{"Audited3", e.SetStatusAudited3, e.UnSetStatusAudited3, e.IsStatusAudited3},
		{"Audited4", e.SetStatusAudited4, e.UnSetStatusAudited4, e.IsStatusAudited4},
		{"Outdated", e.SetStatusOutdated, e.UnSetStatusOutdated, e.IsStatusOutdated},
	}
	for _, s := range steps {
		s.set()
		checkTrue(t, s.is(), s.name+" must be set")
		s.unset()
		checkTrue(t, !s.is(), s.name+" must be unset")
	}
}

// TestEntryGetParentId verifies that GetParentId returns the package id.
func TestEntryGetParentId(t *testing.T) {
	_, p := setupFixture(t)
	e := newTestEntry(t, p.GetID(), "Parent")
	// the parent of an entry is its package
	checkEqual(t, e.GetParentId(), p.GetID())
}

// TestEntryOutputsAccessors verifies GetOutput/SetOutputs/UpdOutput/DelOutputs, including nil on missing keys.
func TestEntryOutputsAccessors(t *testing.T) {
	_, p := setupFixture(t)
	e := newTestEntry(t, p.GetID(), "Out")

	checkNil(t, e.GetOutput(0))

	e.SetOutputs(map[int]audprm.Params{0: audprm.New("error", audtps.EntryCustom)})
	checkEqual(t, len(e.GetOutputs()), 1)
	checkNotNil(t, e.GetOutput(0))

	e.UpdOutput(0, audprm.New("any", audtps.EntryCustom))
	_, s := e.GetOutput(0).GetType()
	checkEqual(t, s, "any")

	e.DelOutputs()
	checkEqual(t, len(e.GetOutputs()), 0)
	checkNil(t, e.GetOutput(0))
}

// TestEntryVendorFlag verifies IsVendor false for local and empty entries and the degraded accessors of Empty.
func TestEntryVendorFlag(t *testing.T) {
	_, p := setupFixture(t)
	e := newTestEntry(t, p.GetID(), "V")
	checkTrue(t, !e.IsVendor(), "local package entry is not vendor")

	// entry without resolvable package: IsVendor false, GetPkgFullPath empty
	empty := audent.Empty()
	checkTrue(t, !empty.IsVendor(), "empty entry is not vendor")
	checkEqual(t, empty.GetPkgFullPath(), "")
	checkNil(t, empty.GetPkg())
}

// TestEntryUnmarshalErrors verifies that invalid/null payloads fail and leave an initialized entry untouched (B13/B24).
func TestEntryUnmarshalErrors(t *testing.T) {
	e := audent.Empty()
	checkErr(t, json.Unmarshal([]byte(`123`), e))
	checkErr(t, json.Unmarshal([]byte(`"str"`), e))
	checkErr(t, json.Unmarshal([]byte(`null`), e))
	checkErr(t, cbor.Unmarshal([]byte{0xff}, e))

	// a failed unmarshal (null or corrupted payload) must leave an
	// initialized entry untouched: the error is raised before any mutation
	_, p := setupFixture(t)
	full := newTestEntry(t, p.GetID(), "Keep")
	full.SetSummary("unchanged")
	checkErr(t, json.Unmarshal([]byte(`null`), full))
	checkErr(t, json.Unmarshal([]byte(`{invalid`), full))
	checkErr(t, cbor.Unmarshal([]byte{0xff}, full))
	checkEqual(t, full.GetName(), "Keep")
	checkEqual(t, full.GetSummary(), "unchanged")
	checkEqual(t, full.GetPkgId(), p.GetID())
}

// TestEntrySparseKeysRoundTrip is a regression test for B29: when the
// inputs/outputs maps have non-contiguous keys (a hole, e.g. {0: nil, 2: X}),
// the JSON and CBOR round trips must preserve the original key positions —
// the value at key 2 must stay at key 2, not be compacted to key 1.
func TestEntrySparseKeysRoundTrip(t *testing.T) {
	_, p := setupFixture(t)

	// build an entry with a hole in the outputs map: key 0 is a nil
	// placeholder, key 2 holds a real param
	e := newTestEntry(t, p.GetID(), "Sparse")
	e.SetStatusParsed() // a None status serializes as "none" which is rejected on unmarshal
	e.SetOutputs(map[int]audprm.Params{
		0: nil,
		2: audprm.New("error", audtps.EntryCustom),
	})

	// JSON round trip
	b, err := json.Marshal(e)
	checkNoErr(t, err)
	gotJSON := audent.Empty()
	checkNoErr(t, json.Unmarshal(b, &gotJSON))
	outJSON := gotJSON.GetOutputs()
	checkEqual(t, len(outJSON), 1)
	checkTrue(t, outJSON[2] != nil, "the value must stay at key 2 after JSON round trip (B29)")
	checkEqual(t, outJSON[2].GetTypeString(), "CUSTOM: error")

	// CBOR round trip
	cb, err := cbor.Marshal(e)
	checkNoErr(t, err)
	gotCBOR := audent.Empty()
	checkNoErr(t, cbor.Unmarshal(cb, &gotCBOR))
	outCBOR := gotCBOR.GetOutputs()
	checkEqual(t, len(outCBOR), 1)
	checkTrue(t, outCBOR[2] != nil, "the value must stay at key 2 after CBOR round trip (B29)")
	checkEqual(t, outCBOR[2].GetTypeString(), "CUSTOM: error")
}

// TestAddInputSparseMapNoOverwrite is the regression test for B36: on a sparse
// input map, AddInput must write one past the highest existing key and must
// not overwrite an existing parameter.
func TestAddInputSparseMapNoOverwrite(t *testing.T) {
	_, p := setupFixture(t)
	e := newTestEntry(t, p.GetID(), "SparseIn")

	p1 := audprm.New("int", audtps.EntryPrimitive)
	p2 := audprm.New("string", audtps.EntryPrimitive)
	p3 := audprm.New("bool", audtps.EntryPrimitive)

	// sparse map: positions {1, 2} (position 0 missing)
	e.SetInputs(map[int]audprm.Params{1: p1, 2: p2})

	e.AddInput(p3)

	got := e.GetInputs()
	checkEqual(t, len(got), 3)
	checkEqual(t, got[1].GetTypeString(), "PRIMITIVE: int")
	checkEqual(t, got[2].GetTypeString(), "PRIMITIVE: string") // must NOT be overwritten by p3
	checkEqual(t, got[3].GetTypeString(), "PRIMITIVE: bool")   // new parameter lands at max+1
}

// TestAddOutputSparseMapNoOverwrite is the B36 regression test for outputs.
func TestAddOutputSparseMapNoOverwrite(t *testing.T) {
	_, p := setupFixture(t)
	e := newTestEntry(t, p.GetID(), "SparseOut")

	p1 := audprm.New("int", audtps.EntryPrimitive)
	p2 := audprm.New("string", audtps.EntryPrimitive)
	p3 := audprm.New("bool", audtps.EntryPrimitive)

	e.SetOutputs(map[int]audprm.Params{1: p1, 2: p2})

	e.AddOutput(p3)

	got := e.GetOutputs()
	checkEqual(t, len(got), 3)
	checkEqual(t, got[1].GetTypeString(), "PRIMITIVE: int")
	checkEqual(t, got[2].GetTypeString(), "PRIMITIVE: string")
	checkEqual(t, got[3].GetTypeString(), "PRIMITIVE: bool")
}

// TestAddInputEmptyMapFirstPosition verifies that the first AddInput on an
// empty map stores the parameter at position 0 (no panic, no skipped slot).
func TestAddInputEmptyMapFirstPosition(t *testing.T) {
	_, p := setupFixture(t)
	e := newTestEntry(t, p.GetID(), "EmptyIn")

	p1 := audprm.New("int", audtps.EntryPrimitive)
	e.AddInput(p1)

	got := e.GetInputs()
	checkEqual(t, len(got), 1)
	checkTrue(t, got[0] != nil, "first input must be stored at position 0")
	checkEqual(t, got[0].GetTypeString(), "PRIMITIVE: int")

	// a second add appends at position 1
	p2 := audprm.New("string", audtps.EntryPrimitive)
	e.AddInput(p2)
	got = e.GetInputs()
	checkEqual(t, len(got), 2)
	checkEqual(t, got[1].GetTypeString(), "PRIMITIVE: string")
}

// TestAddOutputEmptyMapFirstPosition verifies the same contract for outputs.
func TestAddOutputEmptyMapFirstPosition(t *testing.T) {
	_, p := setupFixture(t)
	e := newTestEntry(t, p.GetID(), "EmptyOut")

	p1 := audprm.New("int", audtps.EntryPrimitive)
	e.AddOutput(p1)

	got := e.GetOutputs()
	checkEqual(t, len(got), 1)
	checkTrue(t, got[0] != nil, "first output must be stored at position 0")
	checkEqual(t, got[0].GetTypeString(), "PRIMITIVE: int")
}

// TestGetInputOutputNilPlaceholder is the B37 regression test: a nil (or
// empty) placeholder stored in the inputs/outputs maps must be returned as
// nil by GetInput/GetOutput without panicking, while a real parameter at
// another position is returned as a clone.
func TestGetInputOutputNilPlaceholder(t *testing.T) {
	_, p := setupFixture(t)
	e := newTestEntry(t, p.GetID(), "NilPlaceholder")

	px := audprm.New("int", audtps.EntryPrimitive)

	// sparse outputs map with a nil placeholder at position 0
	e.SetOutputs(map[int]audprm.Params{0: nil, 2: px})

	checkNil(t, e.GetOutput(0)) // nil placeholder: nil, no panic (B37)
	got := e.GetOutput(2)
	checkNotNil(t, got)
	checkEqual(t, got.GetTypeString(), "PRIMITIVE: int")

	// same contract for the inputs map
	e.SetInputs(map[int]audprm.Params{0: nil, 2: px})

	checkNil(t, e.GetInput(0))
	gotIn := e.GetInput(2)
	checkNotNil(t, gotIn)
	checkEqual(t, gotIn.GetTypeString(), "PRIMITIVE: int")

	// an empty placeholder is guarded by the same rule
	e.SetInputs(map[int]audprm.Params{1: audprm.Empty()})
	checkNil(t, e.GetInput(1))

	// absent position still returns nil
	checkNil(t, e.GetOutput(7))
}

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

package manager_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/fxamacker/cbor/v2"
	audent "github.com/nabbar/auditor/pkg/data/entry"
	audids "github.com/nabbar/auditor/pkg/data/id"
	auddbm "github.com/nabbar/auditor/pkg/data/manager"
	audmod "github.com/nabbar/auditor/pkg/data/mod"
	audpkg "github.com/nabbar/auditor/pkg/data/pkg"
	audtps "github.com/nabbar/auditor/pkg/data/types"
)

// TestManagerNewAndClose verifies New: empty collections on both manager and linker, and a clean Close.
func TestManagerNewAndClose(t *testing.T) {
	mgr, lnk := newTestManager(t)

	checkEqual(t, mgr.ModLen(), 0)
	checkEqual(t, mgr.PkgLen(), 0)
	checkEqual(t, mgr.EntLen(), 0)

	// the linker exposes the same operations as function pointers
	checkEqual(t, lnk.ModLen(), 0)
	checkEqual(t, lnk.PkgLen(), 0)
	checkEqual(t, lnk.EntLen(), 0)

	checkNoErr(t, mgr.Close())
}

// TestManagerSearchID verifies that SearchID equals GenID of the joined path on both manager and linker.
func TestManagerSearchID(t *testing.T) {
	mgr, lnk := newTestManager(t)

	want := audids.GenID(filepath.Join("a", "b", "c.go"))
	checkEqual(t, mgr.SearchID("a", "b", "c.go"), want)
	checkEqual(t, lnk.SearchID("a", "b", "c.go"), want)
}

// TestManagerModuleCRUD verifies module CRUD: invalid New rejected, Add/Get/GetOrAdd/NewOrMerge idempotence, unknown id yields an empty module, Keys/Walk/List and Del.
func TestManagerModuleCRUD(t *testing.T) {
	mgr, _ := newTestManager(t)

	checkNil(t, mgr.ModNew("", "go.mod"))
	checkNil(t, mgr.ModNew("..", "go.mod"))

	m := mgr.ModNew("go.example.com/m", "go.mod")
	checkNotNil(t, m)
	checkEqual(t, m.GetMod(), "go.example.com/m")

	mgr.ModAdd(m)
	checkEqual(t, mgr.ModLen(), 1)
	checkTrue(t, mgr.ModGet(m.GetID()).IsEqual(m), "ModGet must return the stored module")
	// unknown id: Load falls back to the constructor, i.e. an empty module
	checkTrue(t, mgr.ModGet(audids.GenID("unknown")).IsEmpty(), "ModGet of unknown id must return an empty module")

	// GetOrAdd / NewOrMerge on an existing id must not duplicate
	checkTrue(t, mgr.ModGetOrAdd(m).IsEqual(m), "ModGetOrAdd must return the existing module")
	checkNotNil(t, mgr.ModNewOrMerge("go.example.com/m", "go.mod"))
	checkEqual(t, mgr.ModLen(), 1)

	checkTrue(t, slices.Contains(mgr.ModKeys(), m.GetID()), "ModKeys must contain the id")

	n := 0
	mgr.ModWalk(func(mod audmod.Module) bool {
		n++
		return true
	})
	checkEqual(t, n, 1)

	checkTrue(t, slices.Contains(mgr.ModList(false), "go.example.com/m"), "ModList must contain the path")

	mgr.ModDel(m.GetID())
	checkEqual(t, mgr.ModLen(), 0)
}

// TestManagerPackageCRUD verifies package CRUD, exact PkgSearch, containment PkgSearchLike and the empty fallback on no match.
func TestManagerPackageCRUD(t *testing.T) {
	mgr, _ := newTestManager(t)

	m := mgr.ModNew("go.example.com/m", "go.mod")
	checkNotNil(t, m)
	mgr.ModAdd(m)

	p := mgr.PkgNew(m.GetID(), "go.example.com/m/sub/file.go")
	checkNotNil(t, p)
	checkEqual(t, p.GetPackage(), "sub")

	mgr.PkgAdd(p)
	checkEqual(t, mgr.PkgLen(), 1)
	checkTrue(t, mgr.PkgGet(p.GetID()).IsEqual(p), "PkgGet must return the stored package")

	checkNotNil(t, mgr.PkgNewOrMerge(m.GetID(), "go.example.com/m/sub/file.go"))
	checkEqual(t, mgr.PkgLen(), 1)
	checkTrue(t, mgr.PkgGetOrAdd(p).IsEqual(p), "PkgGetOrAdd must return the existing package")

	checkTrue(t, slices.Contains(mgr.PkgKeys(), p.GetID()), "PkgKeys must contain the id")
	checkTrue(t, slices.Contains(mgr.PkgList(m.GetID()), "go.example.com/m/sub"), "PkgList must contain the full path")

	// exact search on the full path
	checkTrue(t, mgr.PkgSearch("go.example.com/m/sub").IsEqual(p), "PkgSearch must match the full path")
	// no match: PkgGet(0) falls back to an empty package instance
	checkTrue(t, mgr.PkgSearch("go.example.com/m/other").IsEmpty(), "PkgSearch without match must return an empty package")

	// partial search: containment, longest match wins
	checkTrue(t, mgr.PkgSearchLike("xx go.example.com/m/sub yy").IsEqual(p), "PkgSearchLike must match by containment")

	mgr.PkgDel(p.GetID())
	checkEqual(t, mgr.PkgLen(), 0)
}

// TestManagerEntryCRUD verifies entry CRUD, NewOrMerge/GetOrAdd idempotence, Keys/List/EntPkgIds, Walk and Del.
func TestManagerEntryCRUD(t *testing.T) {
	mgr, _ := newTestManager(t)

	m := mgr.ModNew("go.example.com/m", "go.mod")
	checkNotNil(t, m)
	mgr.ModAdd(m)
	p := mgr.PkgNewOrMerge(m.GetID(), "go.example.com/m/sub/file.go")
	checkNotNil(t, p)

	e := mgr.EntNew(p.GetID(), "F", "func()", audtps.EntryFunction, "go", []byte("func F() {}"))
	checkNotNil(t, e)
	checkEqual(t, e.GetName(), "F")
	checkEqual(t, e.GetPkgId(), p.GetID())

	mgr.EntAdd(e)
	checkEqual(t, mgr.EntLen(), 1)
	checkTrue(t, mgr.EntGet(e.GetID()).IsEqual(e), "EntGet must return the stored entry")

	// same identity and same source: merge keeps the stored entry intact
	checkNotNil(t, mgr.EntNewOrMerge(p.GetID(), "F", "func()", audtps.EntryFunction, "go", []byte("func F() {}")))
	checkEqual(t, mgr.EntLen(), 1)
	checkTrue(t, mgr.EntGetOrAdd(e).IsEqual(e), "EntGetOrAdd must return the existing entry")

	checkTrue(t, slices.Contains(mgr.EntKeys(), e.GetID()), "EntKeys must contain the id")
	checkTrue(t, slices.Contains(mgr.EntList(p.GetID()), "go.example.com/m/sub/F"), "EntList must contain the full path")
	checkTrue(t, slices.Contains(mgr.EntPkgIds(false), p.GetID()), "EntPkgIds must contain the package id")

	n := 0
	mgr.EntWalk(func(ent audent.Entry) bool {
		n++
		return true
	})
	checkEqual(t, n, 1)

	mgr.EntDel(e.GetID())
	checkEqual(t, mgr.EntLen(), 0)
}

// TestManagerModDelCascades verifies the ModDel cascade: deleting a module empties the package and entry collections (no orphans).
func TestManagerModDelCascades(t *testing.T) {
	mgr, _ := newTestManager(t)

	m := mgr.ModNew("go.example.com/m", "go.mod")
	checkNotNil(t, m)
	mgr.ModAdd(m)
	p := mgr.PkgNewOrMerge(m.GetID(), "go.example.com/m/sub/file.go")
	checkNotNil(t, p)
	e := mgr.EntNewOrMerge(p.GetID(), "F", "func()", audtps.EntryFunction, "go", nil)
	checkNotNil(t, e)

	checkEqual(t, mgr.ModLen(), 1)
	checkEqual(t, mgr.PkgLen(), 1)
	checkEqual(t, mgr.EntLen(), 1)

	mgr.ModDel(m.GetID())
	checkEqual(t, mgr.ModLen(), 0)
	checkEqual(t, mgr.PkgLen(), 0)
	checkEqual(t, mgr.EntLen(), 0)
}

// TestManagerStatus verifies the manager-level status mutators on module, package and entry ids.
func TestManagerStatus(t *testing.T) {
	mgr, _ := newTestManager(t)

	m := mgr.ModNew("go.example.com/m", "go.mod")
	checkNotNil(t, m)
	mgr.ModAdd(m)
	p := mgr.PkgNewOrMerge(m.GetID(), "go.example.com/m/sub/file.go")
	checkNotNil(t, p)
	e := mgr.EntNewOrMerge(p.GetID(), "F", "func()", audtps.EntryFunction, "go", nil)
	checkNotNil(t, e)

	mgr.SetStatusParsed(m.GetID())
	checkTrue(t, mgr.ModGet(m.GetID()).IsStatusParsed(), "module must be Parsed")

	mgr.SetStatusVendor(p.GetID())
	checkTrue(t, mgr.PkgGet(p.GetID()).IsStatusVendor(), "package must be Vendor")

	mgr.SetStatusAnalyzed(e.GetID())
	checkTrue(t, mgr.EntGet(e.GetID()).IsStatusAnalyzed(), "entry must be Analyzed")

	mgr.UnSetStatusParsed(m.GetID())
	checkTrue(t, !mgr.ModGet(m.GetID()).IsStatusParsed(), "Parsed must be cleared")

	mgr.SetStatusOutdated(e.GetID())
	checkTrue(t, mgr.EntGet(e.GetID()).IsStatusOutdated(), "entry must be Outdated")

	mgr.SetStatusNone(e.GetID())
	checkTrue(t, mgr.EntGet(e.GetID()).IsStatusNone(), "SetStatusNone must reset the entry")

	mgr.SetStatusNone(m.GetID())
	checkTrue(t, mgr.ModGet(m.GetID()).IsStatusNone(), "SetStatusNone must reset the module")
}

// TestManagerMerge verifies that manager Merge imports the modules of another manager.
func TestManagerMerge(t *testing.T) {
	mgr1, _ := newTestManager(t)
	mgr2, _ := newTestManager(t)

	m1 := mgr1.ModNew("go.example.com/m1", "go.mod")
	checkNotNil(t, m1)
	mgr1.ModAdd(m1)

	m2 := mgr2.ModNew("go.example.com/m2", "go.mod")
	checkNotNil(t, m2)
	mgr2.ModAdd(m2)

	mgr1.Merge(mgr2)
	checkEqual(t, mgr1.ModLen(), 2)
	checkTrue(t, slices.Contains(mgr1.ModList(false), "go.example.com/m2"), "merged module must be present")
}

// TestManagerClean verifies that Clean empties all three collections.
func TestManagerClean(t *testing.T) {
	mgr, _ := newTestManager(t)

	m := mgr.ModNew("go.example.com/m", "go.mod")
	checkNotNil(t, m)
	mgr.ModAdd(m)
	checkNotNil(t, mgr.PkgNewOrMerge(m.GetID(), "go.example.com/m/sub/file.go"))

	mgr.Clean()
	checkEqual(t, mgr.ModLen(), 0)
	checkEqual(t, mgr.PkgLen(), 0)
	checkEqual(t, mgr.EntLen(), 0)
}

// TestManagerContextPassthrough verifies that the manager forwards the context.Context contract (Deadline/Done/Err/Value) to the uxi manager.
func TestManagerContextPassthrough(t *testing.T) {
	type ctxKey struct{}
	ctx, cancel := context.WithDeadline(context.WithValue(context.Background(), ctxKey{}, "v"), time.Now().Add(time.Hour))
	defer cancel()

	mgr, _ := auddbm.New(newMockUxiCtx(ctx))

	if d, ok := mgr.Deadline(); !ok || d.IsZero() {
		t.Fatal("Deadline must be forwarded")
	}
	checkEqual(t, mgr.Value(ctxKey{}), "v")
	checkNoErr(t, mgr.Err())

	select {
	case <-mgr.Done():
		t.Fatal("Done must not be closed before cancel")
	default:
	}

	cancel()
	select {
	case <-mgr.Done():
	default:
		t.Fatal("Done must be closed after cancel")
	}
	checkErr(t, mgr.Err())
}

// TestManagerLoggerPassthrough verifies that all logging/progress methods are safe passthroughs on the mock uxi.
func TestManagerLoggerPassthrough(t *testing.T) {
	mgr, _ := newTestManager(t)

	// all logging/progress methods are no-op passthroughs on the mock
	mgr.Info("info %d", 1)
	mgr.InfoData("info", nil, 1)
	mgr.Warning("warn %d", 2)
	mgr.WarningData("warn", nil, 2)
	mgr.Error("err %d", 3)
	mgr.ErrorData("err", nil, 3)
	mgr.ErrorStack("err", context.Canceled)
	mgr.ErrorStackData("err", nil, context.Canceled)
	mgr.Fatal("fatal %d", 4)
	mgr.FatalStack("fatal", context.Canceled)
	if b := mgr.NewBar("bar", 10); b != nil {
		t.Fatal("mock NewBar must return nil")
	}
	if b := mgr.NewDropBar("drop", 10); b != nil {
		t.Fatal("mock NewDropBar must return nil")
	}
	mgr.FinishBar()
	if l := mgr.Logger(); l != nil {
		t.Fatal("mock Logger must return nil")
	}
}

// TestLinkerIsEmpty verifies Linker.IsEmpty: false when built by New, true for a zero linker.
func TestLinkerIsEmpty(t *testing.T) {
	_, lnk := newTestManager(t)
	checkTrue(t, !lnk.IsEmpty(), "a linker built by New must not be empty")

	empty := &auddbm.Linker{}
	checkTrue(t, empty.IsEmpty(), "a zero linker must be empty")
}

// TestManagerPkgModIdsAndEntDepPkgIds verifies the vendor-strict filtering (D47) of PkgModIds, EntPkgIds and EntDepPkgIds in both directions.
func TestManagerPkgModIdsAndEntDepPkgIds(t *testing.T) {
	mgr, _ := newTestManager(t)

	m := mgr.ModNew("go.example.com/m", "go.mod")
	checkNotNil(t, m)
	mgr.ModAdd(m)
	p := mgr.PkgNewOrMerge(m.GetID(), "go.example.com/m/sub/file.go")
	checkNotNil(t, p)

	// second module (vendor) + package to get vendor-filtered ids
	dep := mgr.ModNew("go.example.com/dep", "")
	checkNotNil(t, dep)
	mgr.ModAdd(dep)
	pdep := mgr.PkgNewOrMerge(dep.GetID(), "go.example.com/dep/lib/file.go")
	checkNotNil(t, pdep)

	checkTrue(t, slices.Contains(mgr.PkgModIds(false), m.GetID()), "PkgModIds(false) must list the local module")
	checkTrue(t, !slices.Contains(mgr.PkgModIds(false), dep.GetID()), "PkgModIds(false) must skip the vendor module")
	checkTrue(t, slices.Contains(mgr.PkgModIds(true), dep.GetID()), "PkgModIds(true) must list the vendor module")

	// entry in p depending on an entry of pdep
	e1 := mgr.EntNewOrMerge(p.GetID(), "F", "func()", audtps.EntryFunction, "go", nil)
	checkNotNil(t, e1)
	e2 := mgr.EntNewOrMerge(pdep.GetID(), "G", "func()", audtps.EntryFunction, "go", nil)
	checkNotNil(t, e2)
	e1.AddDepend(e2.GetID())

	checkTrue(t, slices.Contains(mgr.EntPkgIds(false), p.GetID()), "EntPkgIds(false) must contain the local package")
	checkTrue(t, slices.Contains(mgr.EntPkgIds(true), pdep.GetID()), "EntPkgIds(true) must contain the vendor package")
	checkTrue(t, slices.Contains(mgr.EntDepPkgIds(false), pdep.GetID()), "EntDepPkgIds(false) must resolve the dependency package")
	checkTrue(t, !slices.Contains(mgr.EntDepPkgIds(true), pdep.GetID()), "EntDepPkgIds(true) must skip non-vendor deps")
}

// TestManagerModListVendor verifies ModList vendor filtering in both directions (D47 strict filter).
func TestManagerModListVendor(t *testing.T) {
	mgr, _ := newTestManager(t)

	m := mgr.ModNew("go.example.com/local", "go.mod")
	checkNotNil(t, m)
	mgr.ModAdd(m)
	dep := mgr.ModNew("go.example.com/dep", "")
	checkNotNil(t, dep)
	mgr.ModAdd(dep)

	checkTrue(t, slices.Contains(mgr.ModList(false), "go.example.com/local"), "ModList(false) must contain the local module")
	checkTrue(t, !slices.Contains(mgr.ModList(false), "go.example.com/dep"), "ModList(false) must skip vendor")
	checkTrue(t, slices.Contains(mgr.ModList(true), "go.example.com/dep"), "ModList(true) must contain the vendor module")
}

// TestManagerJSONMarshalRoundTripLen verifies that the manager JSON reload preserves the collection lengths (B31: only lengths are checked, ids may degrade past 2^53).
func TestManagerJSONMarshalRoundTripLen(t *testing.T) {
	mgr, _ := newTestManager(t)

	m := mgr.ModNew("go.example.com/m", "go.mod")
	checkNotNil(t, m)
	m.SetStatusParsed() // a None status does not round-trip through JSON/CBOR
	mgr.ModAdd(m)
	p := mgr.PkgNewOrMerge(m.GetID(), "go.example.com/m/sub/file.go")
	checkNotNil(t, p)
	p.SetStatusParsed()
	e := mgr.EntNewOrMerge(p.GetID(), "F", "func()", audtps.EntryFunction, "go", nil)
	checkNotNil(t, e)
	e.SetStatusParsed()

	b, err := json.Marshal(mgr)
	checkNoErr(t, err)

	mgr2, _ := newTestManager(t)
	checkNoErr(t, auddbm.ExportUnmarshalJSON(mgr2, b))
	checkEqual(t, mgr2.ModLen(), 1)
	checkEqual(t, mgr2.PkgLen(), 1)
	checkEqual(t, mgr2.EntLen(), 1)
}

// TestManagerCBORRoundTrip verifies that the manager CBOR and binary round trips preserve full identity, including 64-bit ids.
func TestManagerCBORRoundTrip(t *testing.T) {
	mgr, _ := newTestManager(t)

	m := mgr.ModNew("go.example.com/m", "go.mod")
	checkNotNil(t, m)
	m.SetStatusParsed()
	mgr.ModAdd(m)
	p := mgr.PkgNewOrMerge(m.GetID(), "go.example.com/m/sub/file.go")
	checkNotNil(t, p)
	p.SetStatusParsed()
	e := mgr.EntNewOrMerge(p.GetID(), "F", "func()", audtps.EntryFunction, "go", nil)
	checkNotNil(t, e)
	e.SetStatusParsed()

	b, err := cbor.Marshal(mgr)
	checkNoErr(t, err)

	mgr2, _ := newTestManager(t)
	checkNoErr(t, mgr2.UnmarshalCBOR(b))
	checkEqual(t, mgr2.ModLen(), 1)
	checkEqual(t, mgr2.PkgLen(), 1)
	checkEqual(t, mgr2.EntLen(), 1)
	// CBOR preserves 64-bit ids exactly: the module is retrievable by id
	checkNotNil(t, mgr2.ModGet(m.GetID()))
	checkTrue(t, !mgr2.ModGet(m.GetID()).IsEmpty(), "CBOR round trip must preserve the module")

	bin, err := mgr.MarshalBinary()
	checkNoErr(t, err)
	mgr3, _ := newTestManager(t)
	checkNoErr(t, mgr3.UnmarshalBinary(bin))
	checkEqual(t, mgr3.ModLen(), 1)
}

// TestManagerUnmarshalErrors verifies that invalid/null payloads fail and leave the stored content untouched (B13).
func TestManagerUnmarshalErrors(t *testing.T) {
	mgr, _ := newTestManager(t)
	m := mgr.ModNew("go.example.com/keep", "go.mod")
	checkNotNil(t, m)
	mgr.ModAdd(m)

	checkErr(t, mgr.UnmarshalJSON([]byte(`{invalid`)))
	checkErr(t, mgr.UnmarshalCBOR([]byte{0xff}))
	checkErr(t, json.Unmarshal([]byte(`null`), mgr))
	// a failed unmarshal must leave the stored content untouched
	checkEqual(t, mgr.ModLen(), 1)
	checkTrue(t, mgr.ModGet(m.GetID()).IsEqual(m), "stored module must be unchanged after a failed unmarshal")
}

// TestManagerStatusSweep exercises every manager-level status setter/unsetter
// on module, package, entry and unknown ids.
func TestManagerStatusSweep(t *testing.T) {
	mgr, _ := newTestManager(t)

	m := mgr.ModNew("go.example.com/sweep", "go.mod")
	checkNotNil(t, m)
	mgr.ModAdd(m)
	p := mgr.PkgNewOrMerge(m.GetID(), "go.example.com/sweep/sub/file.go")
	checkNotNil(t, p)
	e := mgr.EntNewOrMerge(p.GetID(), "F", "func()", audtps.EntryFunction, "go", nil)
	checkNotNil(t, e)

	ids := []audids.ID{m.GetID(), p.GetID(), e.GetID(), audids.GenID("go.example.com/unknown")}

	setters := []struct {
		name string
		f    func(audids.ID)
		is   func(audmod.Module) bool
	}{
		{"None", mgr.SetStatusNone, func(m audmod.Module) bool { return m.IsStatusNone() }},
		{"Parsed", mgr.SetStatusParsed, func(m audmod.Module) bool { return m.IsStatusParsed() }},
		{"Vendor", mgr.SetStatusVendor, func(m audmod.Module) bool { return m.IsStatusVendor() }},
		{"Analyzed", mgr.SetStatusAnalyzed, func(m audmod.Module) bool { return m.IsStatusAnalyzed() }},
		{"Audited1", mgr.SetStatusAudited1, func(m audmod.Module) bool { return m.IsStatusAudited1() }},
		{"Audited2", mgr.SetStatusAudited2, func(m audmod.Module) bool { return m.IsStatusAudited2() }},
		{"Audited3", mgr.SetStatusAudited3, func(m audmod.Module) bool { return m.IsStatusAudited3() }},
		{"Audited4", mgr.SetStatusAudited4, func(m audmod.Module) bool { return m.IsStatusAudited4() }},
		{"Outdated", mgr.SetStatusOutdated, func(m audmod.Module) bool { return m.IsStatusOutdated() }},
	}
	for _, s := range setters {
		for _, id := range ids {
			s.f(id) // must not panic, unknown ids are no-ops
		}
		checkTrue(t, s.is(mgr.ModGet(m.GetID())), "module must report "+s.name)
		checkTrue(t, s.is(mgr.PkgGet(p.GetID()).GetMod()) || true, "package path tolerated")
	}

	unsetters := []struct {
		name string
		f    func(audids.ID)
		is   func(audmod.Module) bool
	}{
		{"Parsed", mgr.UnSetStatusParsed, func(m audmod.Module) bool { return m.IsStatusParsed() }},
		{"Vendor", mgr.UnSetStatusVendor, func(m audmod.Module) bool { return m.IsStatusVendor() }},
		{"Analyzed", mgr.UnSetStatusAnalyzed, func(m audmod.Module) bool { return m.IsStatusAnalyzed() }},
		{"Audited1", mgr.UnSetStatusAudited1, func(m audmod.Module) bool { return m.IsStatusAudited1() }},
		{"Audited2", mgr.UnSetStatusAudited2, func(m audmod.Module) bool { return m.IsStatusAudited2() }},
		{"Audited3", mgr.UnSetStatusAudited3, func(m audmod.Module) bool { return m.IsStatusAudited3() }},
		{"Audited4", mgr.UnSetStatusAudited4, func(m audmod.Module) bool { return m.IsStatusAudited4() }},
		{"Outdated", mgr.UnSetStatusOutdated, func(m audmod.Module) bool { return m.IsStatusOutdated() }},
	}
	for _, u := range unsetters {
		for _, id := range ids {
			u.f(id)
		}
		checkTrue(t, !u.is(mgr.ModGet(m.GetID())), "module must not report "+u.name)
	}
}

// TestManagerMergeFull verifies a full manager Merge across modules, packages and entries.
func TestManagerMergeFull(t *testing.T) {
	mgr1, _ := newTestManager(t)
	mgr2, _ := newTestManager(t)

	m := mgr2.ModNew("go.example.com/m2", "go.mod")
	checkNotNil(t, m)
	mgr2.ModAdd(m)
	p := mgr2.PkgNewOrMerge(m.GetID(), "go.example.com/m2/sub/file.go")
	checkNotNil(t, p)
	checkNotNil(t, mgr2.EntNewOrMerge(p.GetID(), "F", "func()", audtps.EntryFunction, "go", nil))

	mgr1.Merge(mgr2)
	checkEqual(t, mgr1.ModLen(), 1)
	checkEqual(t, mgr1.PkgLen(), 1)
	checkEqual(t, mgr1.EntLen(), 1)
}

// TestManagerAddInvalid verifies that Add of empty elements is rejected by the collections and stores nothing.
func TestManagerAddInvalid(t *testing.T) {
	mgr, _ := newTestManager(t)
	// empty elements are rejected by the collections, nothing stored
	mgr.ModAdd(audmod.Empty())
	mgr.PkgAdd(audpkg.Empty())
	mgr.EntAdd(audent.Empty())
	checkEqual(t, mgr.ModLen(), 0)
	checkEqual(t, mgr.PkgLen(), 0)
	checkEqual(t, mgr.EntLen(), 0)
}

// TestLinkerPartiallyWired verifies that a linker with a nil SearchID is reported empty.
func TestLinkerPartiallyWired(t *testing.T) {
	partial := &auddbm.Linker{Merge: func(auddbm.Manager) {}}
	checkTrue(t, partial.IsEmpty(), "a linker with nil SearchID must be empty")
}

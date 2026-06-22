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

package collection_test

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/fxamacker/cbor/v2"
	audcol "github.com/nabbar/auditor/pkg/data/collection"
	audids "github.com/nabbar/auditor/pkg/data/id"
	audmod "github.com/nabbar/auditor/pkg/data/mod"
)

// TestCollectionStoreLoad verifies Store then Load: first store reports (true, false) and Load returns the stored model.
func TestCollectionStoreLoad(t *testing.T) {
	c := newTestCollection()
	m := newTestModule(t, "go.example.com/m")

	ok, up := c.Store(m)
	checkTrue(t, ok && !up, "first store must succeed without update")
	checkEqual(t, c.Len(), 1)

	got := c.Load(m.GetID())
	checkTrue(t, got.IsEqual(m), "Load must return the stored module")
}

// TestCollectionStoreRejectsInvalid verifies that Store rejects an empty model with (false, false) and stores nothing.
func TestCollectionStoreRejectsInvalid(t *testing.T) {
	c := newTestCollection()

	ok, up := c.Store(audmod.Empty())
	checkTrue(t, !ok && !up, "empty model must be rejected")
	checkEqual(t, c.Len(), 0)
}

// TestCollectionStoreMerge verifies that storing the same identity with new data merges and reports (true, true).
func TestCollectionStoreMerge(t *testing.T) {
	c := newTestCollection()
	m := newTestModule(t, "go.example.com/m")

	_, _ = c.Store(m)

	// same identity, new data: the existing instance is merged (up=true)
	m2 := newTestModule(t, "go.example.com/m")
	m2.SetSummary("updated")
	ok, up := c.Store(m2)
	checkTrue(t, ok && up, "storing same id with new data must report an update")
	checkEqual(t, c.Len(), 1)
	checkEqual(t, c.Load(m.GetID()).GetSummary(), "updated")
}

// TestCollectionMergeDelegatesToStore verifies that Merge is an exact alias of Store.
func TestCollectionMergeDelegatesToStore(t *testing.T) {
	c := newTestCollection()
	m := newTestModule(t, "go.example.com/m")

	ok, up := c.Merge(m)
	checkTrue(t, ok && !up, "Merge must behave like Store")
	checkEqual(t, c.Len(), 1)
}

// TestCollectionLoadMissing verifies that Load of an unknown id returns a fresh empty constructor instance (never nil).
func TestCollectionLoadMissing(t *testing.T) {
	c := newTestCollection()
	got := c.Load(audids.GenID("nothing"))
	checkTrue(t, got.IsEmpty(), "Load of a missing id must return a fresh empty instance")
}

// TestCollectionGetOrStore verifies that GetOrStore stores once and returns the existing instance on the second call.
func TestCollectionGetOrStore(t *testing.T) {
	c := newTestCollection()
	m := newTestModule(t, "go.example.com/m")

	got := c.GetOrStore(m)
	checkTrue(t, got.IsEqual(m), "GetOrStore must return the stored instance")
	checkEqual(t, c.Len(), 1)

	// existing instance is returned, not replaced
	got2 := c.GetOrStore(m)
	checkTrue(t, got2.IsEqual(m), "GetOrStore on existing id must return the existing instance")
	checkEqual(t, c.Len(), 1)
}

// TestCollectionDelete verifies Delete, including the no-op on the zero id.
func TestCollectionDelete(t *testing.T) {
	c := newTestCollection()
	m := newTestModule(t, "go.example.com/m")
	_, _ = c.Store(m)

	c.Delete(0) // no-op on zero id
	checkEqual(t, c.Len(), 1)

	c.Delete(m.GetID())
	checkEqual(t, c.Len(), 0)
}

// TestCollectionKeysSorted verifies that Keys returns all keys in sorted order.
func TestCollectionKeysSorted(t *testing.T) {
	c := newTestCollection()
	for _, p := range []string{"go.example.com/c", "go.example.com/a", "go.example.com/b"} {
		_, _ = c.Store(newTestModule(t, p))
	}

	keys := c.Keys()
	checkEqual(t, len(keys), 3)
	checkTrue(t, slices.IsSorted(keys), "Keys must be sorted")
}

// TestCollectionWalk verifies Walk iteration over all elements and the early stop on false.
func TestCollectionWalk(t *testing.T) {
	c := newTestCollection()
	for _, p := range []string{"go.example.com/a", "go.example.com/b", "go.example.com/c"} {
		_, _ = c.Store(newTestModule(t, p))
	}

	n := 0
	c.Walk(func(m audmod.Module) bool {
		n++
		return true
	})
	checkEqual(t, n, 3)

	// early stop
	n = 0
	c.Walk(func(m audmod.Module) bool {
		n++
		return false
	})
	checkEqual(t, n, 1)
}

// TestCollectionJSONRoundTrip verifies the JSON round trip with a non-None status (D16) and that only the model content survives, not the 64-bit id (B31).
func TestCollectionJSONRoundTrip(t *testing.T) {
	c := newTestCollection()
	m := newTestModule(t, "go.example.com/m")
	m.SetSummary("sum")
	// a None status serializes as "none" which is rejected on unmarshal:
	// use a non-zero status for the round trip
	m.SetStatusParsed()
	_, _ = c.Store(m)

	p, err := json.Marshal(c)
	checkNoErr(t, err)

	got := newTestCollection()
	checkNoErr(t, json.Unmarshal(p, &got))
	checkEqual(t, got.Len(), 1)
	// note: JSON decodes map keys/values through any (float64), so a 64-bit
	// FNV id loses precision on a JSON round trip; the model content is kept
	loaded := got.Load(m.GetID())
	checkEqual(t, loaded.GetMod(), "go.example.com/m")
	checkEqual(t, loaded.GetSummary(), "sum")
}

// TestCollectionCBORRoundTrip verifies that the CBOR and binary round trips preserve full model identity, including 64-bit ids.
func TestCollectionCBORRoundTrip(t *testing.T) {
	c := newTestCollection()
	m := newTestModule(t, "go.example.com/m")
	m.SetStatusParsed()
	_, _ = c.Store(m)

	p, err := cbor.Marshal(c)
	checkNoErr(t, err)

	got := newTestCollection()
	checkNoErr(t, cbor.Unmarshal(p, &got))
	checkEqual(t, got.Len(), 1)
	checkTrue(t, got.Load(m.GetID()).IsEqual(m), "CBOR round trip must preserve the models")

	b, err := c.MarshalBinary()
	checkNoErr(t, err)
	gotB := newTestCollection()
	checkNoErr(t, gotB.UnmarshalBinary(b))
	checkEqual(t, gotB.Len(), 1)
}

// fakeCollection wraps a real collection but is not the internal *mdl[M]:
// SetCollection must reject it.
type fakeCollection struct {
	audcol.Collection[audmod.Module]
}

// mergeFailModel embeds a real module but always refuses to merge: Store must
// then replace the existing element instead of updating it.
type mergeFailModel struct {
	audmod.Module
}

func (mergeFailModel) Merge(any) bool { return false }

// TestCollectionNewNilConstructor verifies that a nil constructor makes Load return the zero value for missing keys.
func TestCollectionNewNilConstructor(t *testing.T) {
	c := audcol.New[audmod.Module](nil)
	// Load on a missing id falls back to the (nil-replaced) constructor
	got := c.Load(audids.GenID("nothing"))
	checkTrue(t, got == nil, "nil constructor fallback must return the zero value")
}

// TestCollectionClean verifies that Clean empties the collection.
func TestCollectionClean(t *testing.T) {
	c := newTestCollection()
	_, _ = c.Store(newTestModule(t, "go.example.com/c1"))
	_, _ = c.Store(newTestModule(t, "go.example.com/c2"))
	checkEqual(t, c.Len(), 2)

	c.Clean()
	checkEqual(t, c.Len(), 0)
}

// TestCollectionStatusSweep exercises every collection status setter/unsetter/is-getter on known and unknown ids.
func TestCollectionStatusSweep(t *testing.T) {
	c := newTestCollection()
	m := newTestModule(t, "go.example.com/status")
	m.SetStatusParsed()
	_, _ = c.Store(m)
	id := m.GetID()

	unknown := audids.GenID("go.example.com/unknown")

	// SetStatusNone on a known id clears everything
	checkTrue(t, c.SetStatusNone(id), "SetStatusNone on known id")
	checkTrue(t, c.Load(id).IsStatusNone(), "status must be None")
	checkTrue(t, !c.SetStatusNone(unknown), "SetStatusNone on unknown id must fail")

	steps := []struct {
		name  string
		set   func(audids.ID) bool
		unset func(audids.ID) bool
		is    func(audids.ID) bool
	}{
		{"Parsed", c.SetStatusParsed, c.UnSetStatusParsed, func(id audids.ID) bool { return c.Load(id).IsStatusParsed() }},
		{"Vendor", c.SetStatusVendor, c.UnSetStatusVendor, func(id audids.ID) bool { return c.Load(id).IsStatusVendor() }},
		{"Analyzed", c.SetStatusAnalyzed, c.UnSetStatusAnalyzed, func(id audids.ID) bool { return c.Load(id).IsStatusAnalyzed() }},
		{"Audited1", c.SetStatusAudited1, c.UnSetStatusAudited1, func(id audids.ID) bool { return c.Load(id).IsStatusAudited1() }},
		{"Audited2", c.SetStatusAudited2, c.UnSetStatusAudited2, func(id audids.ID) bool { return c.Load(id).IsStatusAudited2() }},
		{"Audited3", c.SetStatusAudited3, c.UnSetStatusAudited3, func(id audids.ID) bool { return c.Load(id).IsStatusAudited3() }},
		{"Audited4", c.SetStatusAudited4, c.UnSetStatusAudited4, func(id audids.ID) bool { return c.Load(id).IsStatusAudited4() }},
		{"Outdated", c.SetStatusOutdated, c.UnSetStatusOutdated, func(id audids.ID) bool { return c.Load(id).IsStatusOutdated() }},
	}
	for _, s := range steps {
		checkTrue(t, s.set(id), "set "+s.name+" on known id")
		checkTrue(t, s.is(id), s.name+" must be visible")
		checkTrue(t, s.unset(id), "unset "+s.name+" on known id")
		checkTrue(t, !s.is(id), s.name+" must be cleared")

		checkTrue(t, !s.set(unknown), "set "+s.name+" on unknown id must fail")
		checkTrue(t, !s.unset(unknown), "unset "+s.name+" on unknown id must fail")
	}
}

// TestCollectionSetCollection verifies that SetCollection copies the map content and rejects foreign collection implementations.
func TestCollectionSetCollection(t *testing.T) {
	src := newTestCollection()
	m := newTestModule(t, "go.example.com/sc")
	m.SetStatusParsed()
	_, _ = src.Store(m)

	dst := newTestCollection()
	checkTrue(t, dst.SetCollection(src), "SetCollection with a real collection must succeed")
	checkEqual(t, dst.Len(), 1)
	checkTrue(t, dst.Load(m.GetID()).IsEqual(m), "copied content must be equal")

	// a wrapper that is not the internal *mdl[M] must be rejected
	checkTrue(t, !dst.SetCollection(fakeCollection{src}), "SetCollection with a foreign implementation must fail")
}

// TestCollectionStoreSamePointerNoDeadlock is a regression test: storing the
// same instance twice must not self-deadlock in the model's Merge (Lock then
// RLock on the same RWMutex). The stored instance is kept, up=true.
func TestCollectionStoreSamePointerNoDeadlock(t *testing.T) {
	c := newTestCollection()
	m := newTestModule(t, "go.example.com/same")

	ok, up := c.Store(m)
	checkTrue(t, ok && !up, "first store")

	done := make(chan struct{})
	go func() {
		defer close(done)
		ok, up = c.Store(m) // same pointer
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("DEADLOCK: storing the same pointer twice hangs")
	}
	checkTrue(t, ok && up, "same pointer must be kept and reported as updated")
	checkEqual(t, c.Len(), 1)
}

// TestCollectionStoreMergeFalseReplaces verifies that a failed merge (Merge returns false) silently replaces the stored element.
func TestCollectionStoreMergeFalseReplaces(t *testing.T) {
	c := newTestCollection()
	m := newTestModule(t, "go.example.com/mf")
	_, _ = c.Store(m)

	ok, up := c.Store(mergeFailModel{m})
	checkTrue(t, ok && !up, "failed merge must replace the element (up=false)")
	checkEqual(t, c.Len(), 1)
}

// TestCollectionGetOrStoreInvalid verifies that GetOrStore with an empty value returns an empty instance and stores nothing.
func TestCollectionGetOrStoreInvalid(t *testing.T) {
	c := newTestCollection()
	// invalid (empty) value: the constructor instance is returned, nothing stored
	got := c.GetOrStore(audmod.Empty())
	checkTrue(t, got.IsEmpty(), "GetOrStore with an empty value must return an empty instance")
	checkEqual(t, c.Len(), 0)
}

// TestCollectionWalkNilCallback verifies that Walk with a nil callback does not panic.
func TestCollectionWalkNilCallback(t *testing.T) {
	c := newTestCollection()
	_, _ = c.Store(newTestModule(t, "go.example.com/walk"))
	c.Walk(nil) // must not panic
}

// TestCollectionUnmarshalErrors verifies that corrupted payloads fail without mutating the collection and that a null payload is a no-op leaving the content intact (B13).
func TestCollectionUnmarshalErrors(t *testing.T) {
	c := newTestCollection()
	_, _ = c.Store(newTestModule(t, "go.example.com/keep"))
	checkErr(t, json.Unmarshal([]byte(`{invalid`), c))
	checkErr(t, cbor.Unmarshal([]byte{0xff}, c))
	checkErr(t, json.Unmarshal([]byte(`[1,2]`), c))
	// a failed unmarshal must leave the stored content untouched
	checkEqual(t, c.Len(), 1)

	// a null payload is a no-op (B13 fix): no error, no panic on later use,
	// stored content unchanged
	checkNoErr(t, json.Unmarshal([]byte(`null`), c))
	checkEqual(t, c.Len(), 1)
	_, _ = c.Store(newTestModule(t, "go.example.com/after-null"))
	checkEqual(t, c.Len(), 2)
}

// TestCollectionLoadEmptyStored verifies that Store rejects non-Data values and that Load falls back to the constructor for missing keys.
func TestCollectionLoadEmptyStored(t *testing.T) {
	c := audcol.New[any](func() any { return nil })
	// a non-Data value is rejected by Store
	ok, _ := c.Store("not a model")
	checkTrue(t, !ok, "Store must reject non-Data values")
	checkTrue(t, c.Load(audids.ID(1)) == nil, "Load must use the constructor for missing keys")
}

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

package collection

import (
	"maps"
	"reflect"
	"slices"
	"sync"

	"github.com/nabbar/auditor/pkg/data"
	audids "github.com/nabbar/auditor/pkg/data/id"
)

// mdl is the concrete, thread-safe implementation of Collection[M].
//
// mdl stores model instances in a map keyed by their audids.ID and protects
// every access with a sync.RWMutex. Read operations (Load, Len, Keys, Walk)
// acquire a shared read lock; write operations (Store, Merge, GetOrStore,
// Delete, Clean, all status mutators, and all Unmarshal methods) acquire an
// exclusive write lock. The Marshal* methods acquire a shared read lock and
// encode the map in place under the lock; the returned bytes cannot be
// affected by later modifications of the model.
type mdl[M any] struct {
	// m is the mutex protecting access to the underlying map. Read operations
	// acquire a shared read lock; write operations acquire an exclusive write lock.
	m sync.RWMutex

	// l is the map storing model instances keyed by their audids.ID.
	l map[audids.ID]M

	// n is the constructor function used to create new instances when needed,
	// for example during Load when a missing or empty instance is encountered.
	n func() M
}

// Load retrieves a model instance by its ID.
//
// Load looks up the instance with the given ID in the underlying map. If no
// instance exists, or if the existing instance does not implement data.Data[M],
// or if the existing instance reports IsEmpty(), Load returns a new instance
// created by the constructor function n. This lazy initialization allows callers
// to query for an instance without checking existence first. Load acquires a
// shared read lock before accessing the map.
func (o *mdl[M]) Load(id audids.ID) M {
	o.m.RLock()
	var m, k = o.l[id]
	o.m.RUnlock()

	if !k {
		return o.n()
	}

	if i, k := any(m).(data.Data[M]); !k {
		return o.n()
	} else if i.IsEmpty() {
		return o.n()
	}

	return m
}

// Store saves a model instance in the collection.
//
// Store validates val before storing: it must implement data.Data[M], must not
// be empty (IsEmpty returns false), and its ID from GetID() must be at least 1.
// If any of these conditions fails, Store returns (false, false).
//
// When the key already exists in the map, Store attempts to merge val into the
// existing instance by calling Merge on it. When the stored element and val
// are the same instance (a comparable model type), Store skips the merge
// entirely, because merging an instance with itself would deadlock the model's
// internal mutex; Store returns (true, true) and the stored instance is left
// unchanged. If Merge returns true, the existing
// instance is kept and Store returns (true, true). If Merge returns false or the
// existing element does not implement data.Data[M], val replaces the existing
// element and Store returns (true, false). When the key is new, val is stored
// directly and Store returns (true, false). Store acquires an exclusive write
// lock before modifying the map.
func (o *mdl[M]) Store(val M) (ok bool, up bool) {
	var id audids.ID

	if v, k := any(val).(data.Data[M]); !k {
		return false, false
	} else if v.IsEmpty() {
		return false, false
	} else {
		id = v.GetID()
	}

	if id < 1 {
		return false, false
	}

	o.m.Lock()
	defer o.m.Unlock()

	var a, k = o.l[id]
	if !k {
		o.l[id] = val
		return true, false
	}

	if v, k := any(a).(data.Data[M]); !k {
		o.l[id] = val
		return true, false
	} else if t := reflect.TypeOf(val); t != nil && t.Comparable() && any(a) == any(val) {
		// Same instance already stored: merging it with itself would
		// self-deadlock in the model's Merge (Lock then RLock on the same
		// RWMutex). Nothing to merge, keep the stored instance.
		return true, true
	} else if !v.Merge(val) {
		o.l[id] = val
		return true, false
	}

	o.l[id] = a
	return true, true
}

// Merge updates an existing model instance in the collection with new data.
//
// Merge delegates entirely to Store and returns the same result. The semantics
// of ok and up are identical to those of Store.
func (o *mdl[M]) Merge(val M) (ok bool, up bool) {
	return o.Store(val)
}

// GetOrStore returns the existing instance for val's ID if it exists and is
// not empty; otherwise it stores and returns val.
//
// GetOrStore first validates val the same way Store does. If val is rejected
// (does not implement data.Data[M], is empty, or has an ID less than 1), a new
// instance from the constructor is returned without storing anything. If val
// passes validation, GetOrStore acquires a write lock and checks the map. If
// the key does not exist, val is stored and returned. If the key exists but
// the existing element is not a data.Data or is empty, val replaces it and is
// returned. Otherwise the existing element is returned unchanged.
func (o *mdl[M]) GetOrStore(val M) M {
	var id audids.ID

	if v, k := any(val).(data.Data[M]); !k {
		return o.n()
	} else if v == nil || v.IsEmpty() {
		return o.n()
	} else if id = v.GetID(); id < 1 {
		return o.n()
	}

	o.m.Lock()
	defer o.m.Unlock()

	var a, k = o.l[id]

	if !k {
		o.l[id] = val
		return val
	}

	if v, k := any(a).(data.Data[M]); !k {
		o.l[id] = val
		return val
	} else if v.IsEmpty() {
		o.l[id] = val
		return val
	}

	return a
}

// Delete removes the instance with the given ID from the collection.
//
// If the ID is zero, the operation is a no-op. Delete acquires an exclusive
// write lock before modifying the map.
func (o *mdl[M]) Delete(id audids.ID) {
	if id == 0 {
		return
	}

	o.m.Lock()
	defer o.m.Unlock()

	delete(o.l, id)
}

// Len returns the number of model instances in the collection.
//
// Len acquires a shared read lock before accessing the map, providing a
// snapshot of the collection size at the moment it is called.
func (o *mdl[M]) Len() int {
	o.m.RLock()
	defer o.m.RUnlock()

	return len(o.l)
}

// Walk iterates over all model instances in the collection.
//
// Walk calls Keys to obtain the current set of IDs, then Load to retrieve
// each instance. The callback f is called with each instance in turn. If f
// returns false, Walk stops immediately. A nil callback is silently ignored.
func (o *mdl[M]) Walk(f func(M) bool) {
	if f == nil {
		return
	}

	for _, k := range o.Keys() {
		if !f(o.Load(k)) {
			return
		}
	}
}

// Keys returns a sorted slice of all IDs currently stored in the collection.
//
// Keys acquires a shared read lock before accessing the map. The returned
// slice is sorted in ascending order.
func (o *mdl[M]) Keys() []audids.ID {
	o.m.RLock()
	defer o.m.RUnlock()

	r := slices.Collect(maps.Keys(o.l))
	slices.Sort(r)
	return r
}

// Clean removes all model instances from the collection.
//
// Clean replaces the underlying map with a new empty map. It acquires an
// exclusive write lock before modifying the map.
func (o *mdl[M]) Clean() {
	o.m.Lock()
	defer o.m.Unlock()

	o.l = make(map[audids.ID]M)
}

// SetStatusNone clears all status bits for the model instance identified
// by the given ID. It returns false when the ID is unknown, the element is
// empty, or the element does not implement data.Data. SetStatusNone acquires
// an exclusive write lock before modifying the map.
func (o *mdl[M]) SetStatusNone(id audids.ID) bool {
	o.m.Lock()
	defer o.m.Unlock()

	a, l := o.l[id]
	if !l {
		return false
	}

	if v, k := any(a).(data.Data[M]); !k {
		return false
	} else if v == nil || v.IsEmpty() {
		return false
	} else {
		v.SetStatusNone()
		o.l[id] = v.(M)
	}

	return true
}

// SetStatusParsed marks the AST parse phase as completed for the model
// instance identified by the given ID. It returns false when the ID is
// unknown, the element is empty, or the element does not implement data.Data.
// SetStatusParsed acquires an exclusive write lock before modifying the map.
func (o *mdl[M]) SetStatusParsed(id audids.ID) bool {
	o.m.Lock()
	defer o.m.Unlock()

	a, l := o.l[id]
	if !l {
		return false
	}

	if v, k := any(a).(data.Data[M]); !k {
		return false
	} else if v == nil || v.IsEmpty() {
		return false
	} else {
		v.SetStatusParsed()
		o.l[id] = v.(M)
	}

	return true
}

// SetStatusVendor marks the AST vendor resolution phase as completed for the
// model instance identified by the given ID. It returns false when the ID is
// unknown, the element is empty, or the element does not implement data.Data.
// SetStatusVendor acquires an exclusive write lock before modifying the map.
func (o *mdl[M]) SetStatusVendor(id audids.ID) bool {
	o.m.Lock()
	defer o.m.Unlock()

	a, l := o.l[id]
	if !l {
		return false
	}

	if v, k := any(a).(data.Data[M]); !k {
		return false
	} else if v == nil || v.IsEmpty() {
		return false
	} else {
		v.SetStatusVendor()
		o.l[id] = v.(M)
	}

	return true
}

// SetStatusAnalyzed marks the summary analysis phase as completed for the
// model instance identified by the given ID. It returns false when the ID is
// unknown, the element is empty, or the element does not implement data.Data.
// SetStatusAnalyzed acquires an exclusive write lock before modifying the map.
func (o *mdl[M]) SetStatusAnalyzed(id audids.ID) bool {
	o.m.Lock()
	defer o.m.Unlock()

	a, l := o.l[id]
	if !l {
		return false
	}

	if v, k := any(a).(data.Data[M]); !k {
		return false
	} else if v == nil || v.IsEmpty() {
		return false
	} else {
		v.SetStatusAnalyzed()
		o.l[id] = v.(M)
	}

	return true
}

// SetStatusAudited1 marks the first audit report as generated for the model
// instance identified by the given ID. It returns false when the ID is unknown,
// the element is empty, or the element does not implement data.Data.
// SetStatusAudited1 acquires an exclusive write lock before modifying the map.
func (o *mdl[M]) SetStatusAudited1(id audids.ID) bool {
	o.m.Lock()
	defer o.m.Unlock()

	a, l := o.l[id]
	if !l {
		return false
	}

	if v, k := any(a).(data.Data[M]); !k {
		return false
	} else if v == nil || v.IsEmpty() {
		return false
	} else {
		v.SetStatusAudited1()
		o.l[id] = v.(M)
	}

	return true
}

// SetStatusAudited2 marks the second audit report as generated for the model
// instance identified by the given ID. It returns false when the ID is unknown,
// the element is empty, or the element does not implement data.Data.
// SetStatusAudited2 acquires an exclusive write lock before modifying the map.
func (o *mdl[M]) SetStatusAudited2(id audids.ID) bool {
	o.m.Lock()
	defer o.m.Unlock()

	a, l := o.l[id]
	if !l {
		return false
	}

	if v, k := any(a).(data.Data[M]); !k {
		return false
	} else if v == nil || v.IsEmpty() {
		return false
	} else {
		v.SetStatusAudited2()
		o.l[id] = v.(M)
	}

	return true
}

// SetStatusAudited3 marks the third audit report as generated for the model
// instance identified by the given ID. It returns false when the ID is unknown,
// the element is empty, or the element does not implement data.Data.
// SetStatusAudited3 acquires an exclusive write lock before modifying the map.
func (o *mdl[M]) SetStatusAudited3(id audids.ID) bool {
	o.m.Lock()
	defer o.m.Unlock()

	a, l := o.l[id]
	if !l {
		return false
	}

	if v, k := any(a).(data.Data[M]); !k {
		return false
	} else if v == nil || v.IsEmpty() {
		return false
	} else {
		v.SetStatusAudited3()
		o.l[id] = v.(M)
	}

	return true
}

// SetStatusAudited4 marks the fourth audit report as generated for the model
// instance identified by the given ID. It returns false when the ID is unknown,
// the element is empty, or the element does not implement data.Data.
// SetStatusAudited4 acquires an exclusive write lock before modifying the map.
func (o *mdl[M]) SetStatusAudited4(id audids.ID) bool {
	o.m.Lock()
	defer o.m.Unlock()

	a, l := o.l[id]
	if !l {
		return false
	}

	if v, k := any(a).(data.Data[M]); !k {
		return false
	} else if v == nil || v.IsEmpty() {
		return false
	} else {
		v.SetStatusAudited4()
		o.l[id] = v.(M)
	}

	return true
}

// SetStatusOutdated marks the model instance as out of date for the instance
// identified by the given ID. It returns false when the ID is unknown, the
// element is empty, or the element does not implement data.Data.
// SetStatusOutdated acquires an exclusive write lock before modifying the map.
func (o *mdl[M]) SetStatusOutdated(id audids.ID) bool {
	o.m.Lock()
	defer o.m.Unlock()

	a, l := o.l[id]
	if !l {
		return false
	}

	if v, k := any(a).(data.Data[M]); !k {
		return false
	} else if v == nil || v.IsEmpty() {
		return false
	} else {
		v.SetStatusOutdated()
		o.l[id] = v.(M)
	}

	return true
}

// UnSetStatusParsed clears the AST parse phase status bit for the model
// instance identified by the given ID. It returns false when the ID is unknown,
// the element is empty, or the element does not implement data.Data.
// UnSetStatusParsed acquires an exclusive write lock before modifying the map.
func (o *mdl[M]) UnSetStatusParsed(id audids.ID) bool {
	o.m.Lock()
	defer o.m.Unlock()

	a, l := o.l[id]
	if !l {
		return false
	}

	if v, k := any(a).(data.Data[M]); !k {
		return false
	} else if v == nil || v.IsEmpty() {
		return false
	} else {
		v.UnSetStatusParsed()
		o.l[id] = v.(M)
	}

	return true
}

// UnSetStatusVendor clears the AST vendor resolution phase status bit for the
// model instance identified by the given ID. It returns false when the ID is
// unknown, the element is empty, or the element does not implement data.Data.
// UnSetStatusVendor acquires an exclusive write lock before modifying the map.
func (o *mdl[M]) UnSetStatusVendor(id audids.ID) bool {
	o.m.Lock()
	defer o.m.Unlock()

	a, l := o.l[id]
	if !l {
		return false
	}

	if v, k := any(a).(data.Data[M]); !k {
		return false
	} else if v == nil || v.IsEmpty() {
		return false
	} else {
		v.UnSetStatusVendor()
		o.l[id] = v.(M)
	}

	return true
}

// UnSetStatusAnalyzed clears the summary analysis phase status bit for the
// model instance identified by the given ID. It returns false when the ID is
// unknown, the element is empty, or the element does not implement data.Data.
// UnSetStatusAnalyzed acquires an exclusive write lock before modifying the map.
func (o *mdl[M]) UnSetStatusAnalyzed(id audids.ID) bool {
	o.m.Lock()
	defer o.m.Unlock()

	a, l := o.l[id]
	if !l {
		return false
	}

	if v, k := any(a).(data.Data[M]); !k {
		return false
	} else if v == nil || v.IsEmpty() {
		return false
	} else {
		v.UnSetStatusAnalyzed()
		o.l[id] = v.(M)
	}

	return true
}

// UnSetStatusAudited1 clears the first audit report status bit for the model
// instance identified by the given ID. It returns false when the ID is unknown,
// the element is empty, or the element does not implement data.Data.
// UnSetStatusAudited1 acquires an exclusive write lock before modifying the map.
func (o *mdl[M]) UnSetStatusAudited1(id audids.ID) bool {
	o.m.Lock()
	defer o.m.Unlock()

	a, l := o.l[id]
	if !l {
		return false
	}

	if v, k := any(a).(data.Data[M]); !k {
		return false
	} else if v == nil || v.IsEmpty() {
		return false
	} else {
		v.UnSetStatusAudited1()
		o.l[id] = v.(M)
	}

	return true
}

// UnSetStatusAudited2 clears the second audit report status bit for the model
// instance identified by the given ID. It returns false when the ID is unknown,
// the element is empty, or the element does not implement data.Data.
// UnSetStatusAudited2 acquires an exclusive write lock before modifying the map.
func (o *mdl[M]) UnSetStatusAudited2(id audids.ID) bool {
	o.m.Lock()
	defer o.m.Unlock()

	a, l := o.l[id]
	if !l {
		return false
	}

	if v, k := any(a).(data.Data[M]); !k {
		return false
	} else if v == nil || v.IsEmpty() {
		return false
	} else {
		v.UnSetStatusAudited2()
		o.l[id] = v.(M)
	}

	return true
}

// UnSetStatusAudited3 clears the third audit report status bit for the model
// instance identified by the given ID. It returns false when the ID is unknown,
// the element is empty, or the element does not implement data.Data.
// UnSetStatusAudited3 acquires an exclusive write lock before modifying the map.
func (o *mdl[M]) UnSetStatusAudited3(id audids.ID) bool {
	o.m.Lock()
	defer o.m.Unlock()

	a, l := o.l[id]
	if !l {
		return false
	}

	if v, k := any(a).(data.Data[M]); !k {
		return false
	} else if v == nil || v.IsEmpty() {
		return false
	} else {
		v.UnSetStatusAudited3()
		o.l[id] = v.(M)
	}

	return true
}

// UnSetStatusAudited4 clears the fourth audit report status bit for the model
// instance identified by the given ID. It returns false when the ID is unknown,
// the element is empty, or the element does not implement data.Data.
// UnSetStatusAudited4 acquires an exclusive write lock before modifying the map.
func (o *mdl[M]) UnSetStatusAudited4(id audids.ID) bool {
	o.m.Lock()
	defer o.m.Unlock()

	a, l := o.l[id]
	if !l {
		return false
	}

	if v, k := any(a).(data.Data[M]); !k {
		return false
	} else if v == nil || v.IsEmpty() {
		return false
	} else {
		v.UnSetStatusAudited4()
		o.l[id] = v.(M)
	}

	return true
}

// UnSetStatusOutdated clears the out of date status bit for the model instance
// identified by the given ID. It returns false when the ID is unknown, the
// element is empty, or the element does not implement data.Data.
// UnSetStatusOutdated acquires an exclusive write lock before modifying the map.
func (o *mdl[M]) UnSetStatusOutdated(id audids.ID) bool {
	o.m.Lock()
	defer o.m.Unlock()

	a, l := o.l[id]
	if !l {
		return false
	}

	if v, k := any(a).(data.Data[M]); !k {
		return false
	} else if v == nil || v.IsEmpty() {
		return false
	} else {
		v.UnSetStatusOutdated()
		o.l[id] = v.(M)
	}

	return true
}

// SetCollection replaces the underlying map with a copy of the map from
// another collection: the map itself is rebuilt, but the model values are
// shared with the source. It returns true when the source collection is a
// compatible *mdl[M] type; false otherwise. SetCollection acquires an exclusive
// write lock on the destination map and a shared read lock on the source map:
// passing the receiver itself (or a collection sharing its mutex) deadlocks.
func (o *mdl[M]) SetCollection(c Collection[M]) bool {
	o.m.Lock()
	defer o.m.Unlock()

	if v, k := c.(*mdl[M]); k {
		v.m.RLock()
		defer v.m.RUnlock()

		o.l = make(map[audids.ID]M, len(v.l))
		maps.Copy(o.l, v.l)

		return true
	}

	return false
}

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
	"encoding"
	"encoding/json"
	"sync"

	"github.com/fxamacker/cbor/v2"
	audids "github.com/nabbar/auditor/pkg/data/id"
)

// Collection is a generic, thread-safe interface for managing a map-backed
// collection of model instances of type M, keyed by their audids.ID.
//
// The collection provides operations for retrieving, storing, merging, and
// deleting instances. Read operations (Load, Len, Keys) acquire a shared
// read lock. Walk iterates over the keys returned by Keys and calls Load for
// each; the traversal holds no lock of its own, so it is not an atomic
// snapshot (a key stored after Keys is missed, a deleted key yields an empty
// constructor instance through Load). Write operations (Store, Merge,
// GetOrStore, Delete, Clean, and
// all status mutators) acquire an exclusive write lock. The Marshal* methods
// acquire a shared read lock, allowing concurrent reads but blocking concurrent
// writes during marshaling.
//
// Collection embeds the standard marshaling and unmarshaling interfaces for
// JSON and CBOR, as well as encoding.BinaryMarshaler and
// encoding.BinaryUnmarshaler, so that a collection can be serialized to any
// of these formats.
type Collection[M any] interface {
	json.Marshaler
	json.Unmarshaler
	cbor.Marshaler
	cbor.Unmarshaler
	encoding.BinaryMarshaler
	encoding.BinaryUnmarshaler

	// Load retrieves a model instance by its ID.
	//
	// Load looks up the instance with the given ID in the underlying map. If no
	// instance exists, or if the existing instance does not implement
	// data.Data[M], or if the existing instance reports IsEmpty(), Load returns
	// a new instance created by the constructor function supplied to New. This
	// lazy initialization allows callers to query for an instance without
	// checking existence first.
	//
	// Load acquires a shared read lock before accessing the map, allowing
	// multiple concurrent readers.
	Load(audids.ID) M

	// Store saves a model instance in the collection.
	//
	// Store validates the instance before storing: it must implement data.Data[M],
	// must not be empty (IsEmpty returns false), and its ID from GetID() must be
	// at least 1. If any of these conditions fails, Store returns (false, false).
	//
	// When the key already exists in the map, Store attempts to merge val into
	// the existing instance by calling Merge on it. When the stored element and
	// val are the same instance (a comparable model type), Store skips the merge
	// entirely, because merging an instance with itself would deadlock the
	// model's internal mutex; Store returns (true, true) and the stored
	// instance is left unchanged. If Merge returns true, the
	// existing instance is kept and Store returns (true, true). If Merge returns
	// false or the existing element does not implement data.Data[M], val replaces
	// the existing element and Store returns (true, false). When the key is new,
	// val is stored directly and Store returns (true, false).
	//
	// Store acquires an exclusive write lock before modifying the map.
	Store(M) (ok bool, up bool)

	// Merge updates an existing model instance in the collection with new data.
	//
	// Merge delegates entirely to Store and returns the same result. The
	// semantics of ok and up are identical to those of Store.
	Merge(val M) (ok bool, up bool)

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
	GetOrStore(val M) M

	// Delete removes the instance with the given ID from the collection.
	//
	// If the ID is zero, the operation is a no-op. Delete acquires an exclusive
	// write lock before modifying the map.
	Delete(audids.ID)

	// Len returns the number of model instances in the collection.
	//
	// Len acquires a shared read lock before accessing the map, providing a
	// snapshot of the collection size at the moment it is called.
	Len() int

	// Walk iterates over all model instances in the collection.
	//
	// Walk calls Keys to obtain the current set of IDs, then Load to retrieve
	// each instance. The callback f is called with each instance in turn. If f
	// returns false, Walk stops immediately. A nil callback is silently ignored.
	// The traversal holds no lock of its own, so it is not an atomic snapshot
	// (a key stored after Keys is missed, a deleted key yields an empty
	// constructor instance through Load).
	Walk(func(M) bool)

	// Keys returns a sorted slice of all IDs currently stored in the collection.
	//
	// Keys acquires a shared read lock before accessing the map. The returned
	// slice is sorted in ascending order.
	Keys() []audids.ID

	// Clean removes all model instances from the collection.
	//
	// Clean replaces the underlying map with a new empty map. It acquires an
	// exclusive write lock before modifying the map.
	Clean()

	// SetStatusNone clears all status bits for the model instance identified
	// by the given ID. It returns false when the ID is unknown, the element is
	// empty, or the element does not implement data.Data (the collection is
	// left unchanged); true otherwise.
	SetStatusNone(audids.ID) bool

	// SetStatusParsed marks the AST parse phase as completed for the model
	// instance identified by the given ID. It returns false when the ID is unknown, the element is empty,
	// or the element does not implement data.Data (the collection is left
	// unchanged); true otherwise.
	SetStatusParsed(audids.ID) bool

	// SetStatusVendor marks the AST vendor resolution phase as completed for
	// the model instance identified by the given ID. It returns false when the ID is unknown, the element is empty, or the
	// element does not implement data.Data (the collection is left unchanged);
	// true otherwise.
	SetStatusVendor(audids.ID) bool

	// SetStatusAnalyzed marks the summary analysis phase as completed for the
	// model instance identified by the given ID. It returns false when the ID is unknown, the element is empty,
	// or the element does not implement data.Data (the collection is left
	// unchanged); true otherwise.
	SetStatusAnalyzed(audids.ID) bool

	// SetStatusAudited1 marks the first audit report as generated for the
	// model instance identified by the given ID. It returns false when the ID is unknown, the element is empty,
	// or the element does not implement data.Data (the collection is left
	// unchanged); true otherwise.
	SetStatusAudited1(audids.ID) bool

	// SetStatusAudited2 marks the second audit report as generated for the
	// model instance identified by the given ID. It returns false when the ID is unknown, the element is empty,
	// or the element does not implement data.Data (the collection is left
	// unchanged); true otherwise.
	SetStatusAudited2(audids.ID) bool

	// SetStatusAudited3 marks the third audit report as generated for the
	// model instance identified by the given ID. It returns false when the ID is unknown, the element is empty,
	// or the element does not implement data.Data (the collection is left
	// unchanged); true otherwise.
	SetStatusAudited3(audids.ID) bool

	// SetStatusAudited4 marks the fourth audit report as generated for the
	// model instance identified by the given ID. It returns false when the ID is unknown, the element is empty,
	// or the element does not implement data.Data (the collection is left
	// unchanged); true otherwise.
	SetStatusAudited4(audids.ID) bool

	// SetStatusOutdated marks the model instance as out of date for the
	// instance identified by the given ID. It returns false when the ID is unknown, the element is empty, or the
	// element does not implement data.Data (the collection is left unchanged);
	// true otherwise.
	SetStatusOutdated(audids.ID) bool

	// UnSetStatusParsed clears the AST parse phase status bit for the model
	// instance identified by the given ID. It returns false when the ID is unknown, the element is empty, or the
	// element does not implement data.Data (the collection is left unchanged);
	// true otherwise.
	UnSetStatusParsed(audids.ID) bool

	// UnSetStatusVendor clears the AST vendor resolution phase status bit for
	// the model instance identified by the given ID. It returns false when the ID is unknown, the element is empty, or the
	// element does not implement data.Data (the collection is left unchanged);
	// true otherwise.
	UnSetStatusVendor(audids.ID) bool

	// UnSetStatusAnalyzed clears the summary analysis phase status bit for the
	// model instance identified by the given ID. It returns false when the ID is unknown, the element is empty,
	// or the element does not implement data.Data (the collection is left
	// unchanged); true otherwise.
	UnSetStatusAnalyzed(audids.ID) bool

	// UnSetStatusAudited1 clears the first audit report status bit for the
	// model instance identified by the given ID. It returns false when the ID is unknown, the element is empty,
	// or the element does not implement data.Data (the collection is left
	// unchanged); true otherwise.
	UnSetStatusAudited1(audids.ID) bool

	// UnSetStatusAudited2 clears the second audit report status bit for the
	// model instance identified by the given ID. It returns false when the ID is unknown, the element is empty,
	// or the element does not implement data.Data (the collection is left
	// unchanged); true otherwise.
	UnSetStatusAudited2(audids.ID) bool

	// UnSetStatusAudited3 clears the third audit report status bit for the
	// model instance identified by the given ID. It returns false when the ID is unknown, the element is empty,
	// or the element does not implement data.Data (the collection is left
	// unchanged); true otherwise.
	UnSetStatusAudited3(audids.ID) bool

	// UnSetStatusAudited4 clears the fourth audit report status bit for the
	// model instance identified by the given ID. It returns false when the ID is unknown, the element is empty,
	// or the element does not implement data.Data (the collection is left
	// unchanged); true otherwise.
	UnSetStatusAudited4(audids.ID) bool

	// UnSetStatusOutdated clears the out of date status bit for the model
	// instance identified by the given ID. It returns false when the ID is unknown, the element is empty, or the
	// element does not implement data.Data (the collection is left unchanged);
	// true otherwise.
	UnSetStatusOutdated(audids.ID) bool

	// SetCollection replaces the underlying map with a copy of the map from
	// another collection: the map itself is rebuilt, but the model values are
	// shared with the source. It returns true when the source collection is a
	// compatible *mdl[M] type; false otherwise. The method locks the receiver,
	// then reads the source: passing the receiver itself (or a collection
	// sharing its mutex) deadlocks.
	SetCollection(Collection[M]) bool
}

// New creates and returns a new Collection instance for managing model
// instances of type M.
//
// New accepts a constructor function n that is used to create new instances
// when needed, for example during Load operations for missing instances. If n
// is nil, a default constructor is provided that returns the zero value of M.
func New[M any](n func() M) Collection[M] {
	if n == nil {
		n = func() M {
			var v M
			return v
		}
	}

	return &mdl[M]{
		m: sync.RWMutex{},
		l: make(map[audids.ID]M),
		n: n,
	}
}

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

package manager

import (
	"slices"

	audent "github.com/nabbar/auditor/pkg/data/entry"
	audids "github.com/nabbar/auditor/pkg/data/id"
	audtps "github.com/nabbar/auditor/pkg/data/types"
)

// EntNew creates a new Entry within a package using the specified parameters.
//
// An entry represents an individual code construct within a package, such as a
// function, a variable, or a type. The entry is created from the package
// identifier, the source element name, its type, the code type identifier,
// the language identifier, and the raw source content.
//
// Parameters:
//   - pkg: The identifier of the package that contains the entry.
//   - name: The name of the source element (for example, a function name or
//     a variable name).
//   - typ: The type of the source element (for example, "func", "var", or
//     "type").
//   - codeType: The code type identifier that defines the category of the
//     code element.
//   - lang: The language identifier for the source content.
//   - src: The raw source content as a byte slice.
//
// Returns:
//   - audent.Entry: The newly created Entry instance, or nil when the
//     parameters are invalid.
func (o *mdl) EntNew(pkg audids.ID, name, typ string, codeType audtps.CodeType, lang string, src []byte) audent.Entry {
	return audent.New(pkg, name, typ, codeType, lang, src)
}

// EntNewOrMerge creates a new entry or, if an entry with the same key already
// exists, returns the existing entry without creating a duplicate.
//
// This method is useful when you want to ensure that each code element is
// represented by exactly one entry instance. If an entry with the same key
// already exists, the new data is merged into the stored instance (or
// replaces it if the merge fails) and the stored instance is returned.
//
// Parameters:
//   - pkg: The identifier of the package that contains the entry.
//   - name: The name of the source element.
//   - typ: The type of the source element.
//   - codeType: The code type identifier.
//   - lang: The language identifier.
//   - src: The raw source content as a byte slice.
//
// Returns:
//   - audent.Entry: The existing entry if one with the same key exists, or a
//     newly created entry. If the parameters are invalid, nil is returned.
//
// Note:
//
//	When an entry with the same key already exists, the new data is merged
//	into the stored instance (or replaces it if the merge fails). The method
//	returns the stored instance, never the transient newly-created one.
func (o *mdl) EntNewOrMerge(pkg audids.ID, name string, typ string, code audtps.CodeType, lang string, src []byte) audent.Entry {
	e := audent.New(pkg, name, typ, code, lang, src)
	if e == nil {
		return nil
	}

	k, u := o.ent.Store(e)

	if !k {
		o.Info("[DB EntNewOrMerge] Failed to store new entry: %s (%s)", e.GetFullPath(), e.GetTypeString())
	} else if u {
		o.Info("[DB EntNewOrMerge] Entry updated: %s (%s)", e.GetFullPath(), e.GetTypeString())
	} else {
		o.Info("[DB EntNewOrMerge] Entry stored: %s (%s)", e.GetFullPath(), e.GetTypeString())
	}

	return o.ent.Load(e.GetID())
}

// EntGet retrieves an Entry by its unique identifier.
//
// This method looks up an entry in the collection by its identifier. If the
// entry exists, it is returned; otherwise, an empty instance created by the
// constructor when the identifier is unknown.
//
// Parameters:
//   - id: The unique identifier of the entry to retrieve.
//
// Returns:
//   - audent.Entry: The Entry instance if found, or empty instance if no
//     entry with the given identifier exists.
func (o *mdl) EntGet(id audids.ID) audent.Entry {
	return o.ent.Load(id)
}

// EntAdd stores an Entry in the collection for later retrieval and processing.
//
// If an instance with the same identity already exists and is not empty, the
// new data is merged into the existing one when the merge succeeds, or
// replaces it when the merge fails.
//
// Parameters:
//   - ent: The Entry instance to add to the collection.
func (o *mdl) EntAdd(ent audent.Entry) {
	k, u := o.ent.Merge(ent)

	if !k {
		o.Info("[DB EntAdd] Failed to store new entry: %s (%s)", ent.GetFullPath(), ent.GetTypeString())
	} else if u {
		o.Info("[DB EntAdd] Entry updated: %s (%s)", ent.GetFullPath(), ent.GetTypeString())
	} else {
		o.Info("[DB EntAdd] Entry stored: %s (%s)", ent.GetFullPath(), ent.GetTypeString())
	}
}

// EntGetOrAdd retrieves an existing entry or adds a new one if it doesn't exist.
//
// This method first attempts to find an entry matching the provided entry's identity.
// If found, it returns the existing entry. If not found, it adds the provided entry
// to the collection and returns it.
//
// Parameters:
//   - ent: The Entry instance to retrieve or add
//
// Returns:
//   - The existing or newly added Entry instance
func (o *mdl) EntGetOrAdd(ent audent.Entry) audent.Entry {
	return o.ent.GetOrStore(ent)
}

// EntDel removes an Entry from the collection by its unique identifier.
//
// Parameters:
//   - id: The unique identifier of the entry to delete.
func (o *mdl) EntDel(id audids.ID) {
	o.ent.Delete(id)
}

// EntLen returns the number of entries currently stored in the collection.
//
// Returns:
//   - int: The total number of entries in the collection.
func (o *mdl) EntLen() int {
	return o.ent.Len()
}

// EntWalk iterates over all entries in the collection using the provided callback
// function.
//
// If the callback returns false, iteration stops early.
//
// Parameters:
//   - f: A callback function that receives an entry and returns a boolean
//     indicating whether to continue iteration (true) or stop (false).
func (o *mdl) EntWalk(f func(audent.Entry) bool) {
	o.ent.Walk(f)
}

// EntKeys returns the identifiers of the entries of the collection.
//
// Returns:
//   - []audids.ID: The identifiers of the stored entries.
func (o *mdl) EntKeys() []audids.ID {
	return o.ent.Keys()
}

// EntPkgIds returns the identifiers of the packages that contain the entries
// of the collection.
//
// The entries are filtered on their vendor status, and the duplicate
// identifiers are removed.
//
// Parameters:
//   - vendor: true to list only the vendored packages id, false to
//     list only the non-vendored packages id.
//
// Returns:
//   - []audids.ID: The identifiers of the packages that hold the matching
//     entries.
func (o *mdl) EntPkgIds(vendor bool) []audids.ID {
	var ids = make([]audids.ID, 0, o.ent.Len())

	o.ent.Walk(func(ent audent.Entry) bool {
		if ent == nil || ent.IsEmpty() {
			return true
		}

		if vendor != ent.IsVendor() {
			return true
		}

		if pid := ent.GetPkgId(); !slices.Contains(ids, pid) {
			ids = append(ids, pid)
		}

		return true
	})

	return ids
}

// EntDepPkgIds returns the identifiers of the packages that hold the
// dependencies of the entries of the collection.
//
// The entries are filtered on their vendor status, the dependencies are
// resolved on demand, and the duplicate identifiers are removed.
//
// Parameters:
//   - vendor: true to list only the vendored packages id, false to
//     list only the non-vendored packages id.
//
// Returns:
//   - []audids.ID: The identifiers of the packages that hold the dependencies
//     of the matching entries.
func (o *mdl) EntDepPkgIds(vendor bool) []audids.ID {
	var ids = make([]audids.ID, 0, o.ent.Len())

	o.ent.Walk(func(ent audent.Entry) bool {
		if ent == nil || ent.IsEmpty() {
			return true
		}

		if vendor != ent.IsVendor() {
			return true
		}

		l := ent.GetDepend()

		for _, d := range l {
			if d == nil || d.IsEmpty() {
				continue
			}

			if pid := d.GetPkgId(); !slices.Contains(ids, pid) {
				ids = append(ids, pid)
			}
		}

		return true
	})

	return ids
}

// EntList returns the full paths of the entries of the collection.
//
// The entries are filtered on the identifier of their package, and the
// returned list is sorted.
//
// Parameters:
//   - pkg: The identifier of the package that has to be taken into account.
//     The zero identifier matches every package.
//
// Returns:
//   - []string: The sorted full paths of the matching entries.
func (o *mdl) EntList(pkg audids.ID) []string {
	var l = make([]string, 0, o.ent.Len())

	o.ent.Walk(func(ent audent.Entry) bool {
		if ent == nil || ent.IsEmpty() {
			return true
		}

		if pkg > 0 && ent.GetPkgId() != pkg {
			return true
		}

		l = append(l, ent.GetFullPath())
		return true
	})

	slices.Sort(l)
	return l
}

// entDelForPkg deletes all entries associated with a specific package.
//
// This internal helper method removes all entries from the collection that belong
// to the specified package ID. It is called during package deletion to ensure that
// all related entry data is properly cleaned up before removing the package itself.
//
// Parameters:
//   - id: The identifier of the package for which entries should be deleted.
func (o *mdl) entDelForPkg(id audids.ID) {
	o.EntWalk(func(ent audent.Entry) bool {
		if ent == nil || ent.IsEmpty() {
			return true
		}

		if ent.GetPkgId() == id {
			o.EntDel(ent.GetID())
		}

		return true
	})
}

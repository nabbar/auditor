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
	"encoding/json"
	"errors"

	"github.com/fxamacker/cbor/v2"
	audcol "github.com/nabbar/auditor/pkg/data/collection"
	audent "github.com/nabbar/auditor/pkg/data/entry"
	audmod "github.com/nabbar/auditor/pkg/data/mod"
	audpkg "github.com/nabbar/auditor/pkg/data/pkg"
)

// Export is the intermediate structure used for serializing and deserializing
// the manager's collections of modules, packages, and entries.
//
// It holds the three collections and is marshaled into JSON or CBOR format.
// The Mod field is tagged as "lib" in JSON output to avoid name collision
// with the standard Go "mod" key.
type Export struct {
	// Mod is the collection of modules.
	Mod audcol.Collection[audmod.Module] `json:"lib"`

	// Pkg is the collection of packages.
	Pkg audcol.Collection[audpkg.Package] `json:"pkg"`

	// Ent is the collection of entries.
	Ent audcol.Collection[audent.Entry] `json:"ent"`
}

// MarshalJSON implements the json.Marshaler interface for the mdl type.
//
// MarshalJSON builds an Export value from the three collections held by the
// manager and delegates to json.Marshal to produce the JSON byte slice.
//
// Returns:
//   - []byte: JSON-encoded representation of the manager's data
//   - error: Any error that occurred during serialization
func (o *mdl) MarshalJSON() ([]byte, error) {
	return json.Marshal(o.marshallObj())
}

// UnmarshalJSON implements the json.Unmarshaler interface for the mdl type.
//
// UnmarshalJSON creates an Export value via unmarshallObj, decodes the JSON
// byte slice into it, then applies the decoded collections to the current
// manager instance via unmarshallApply.
//
// Parameters:
//   - p: JSON-encoded byte slice containing manager data
//
// Returns:
//   - error: Any error that occurred during deserialization
func (o *mdl) UnmarshalJSON(p []byte) error {
	var r = o.unmarshallObj()

	if e := json.Unmarshal(p, &r); e != nil {
		return e
	}

	return o.unmarshallApply(r)
}

// MarshalCBOR implements the cbor.Marshaler interface for the mdl type.
//
// MarshalCBOR builds an Export value from the three collections held by the
// manager and delegates to cbor.Marshal to produce the CBOR byte slice.
// CBOR is a binary serialization format defined in RFC 7049.
//
// See also: github.com/fxamacker/cbor
//
// Returns:
//   - []byte: CBOR-encoded representation of the manager's data
//   - error: Any error that occurred during serialization
func (o *mdl) MarshalCBOR() ([]byte, error) {
	return cbor.Marshal(o.marshallObj())
}

// UnmarshalCBOR implements the cbor.Unmarshaler interface for the mdl type.
//
// UnmarshalCBOR creates an Export value via unmarshallObj, decodes the CBOR
// byte slice into it, then applies the decoded collections to the current
// manager instance via unmarshallApply.
//
// See also: github.com/fxamacker/cbor
//
// Parameters:
//   - p: CBOR-encoded byte slice containing manager data
//
// Returns:
//   - error: Any error that occurred during deserialization
func (o *mdl) UnmarshalCBOR(p []byte) error {
	var r = o.unmarshallObj()

	if e := cbor.Unmarshal(p, &r); e != nil {
		return e
	}

	return o.unmarshallApply(r)
}

// MarshalBinary implements the encoding.BinaryMarshaler interface for the mdl type.
//
// MarshalBinary delegates to MarshalCBOR, using CBOR as the binary
// serialization format.
//
// Returns:
//   - []byte: CBOR-encoded representation of the manager's data
//   - error: Any error that occurred during serialization
func (o *mdl) MarshalBinary() ([]byte, error) {
	return o.MarshalCBOR()
}

// UnmarshalBinary implements the encoding.BinaryUnmarshaler interface for the
// mdl type.
//
// UnmarshalBinary delegates to UnmarshalCBOR, expecting the byte slice to be
// in CBOR format.
//
// Parameters:
//   - p: CBOR-encoded byte slice containing manager data
//
// Returns:
//   - error: Any error that occurred during deserialization
func (o *mdl) UnmarshalBinary(p []byte) error {
	return o.UnmarshalCBOR(p)
}

// marshallObj builds an Export value from the three collections held by the
// manager for serialization.
//
// marshallObj wraps the module, package, and entry collections into an Export
// struct, which is then marshaled by MarshalJSON, MarshalCBOR, and their
// binary counterparts. This indirection ensures that the serialization format
// is decoupled from the internal representation of the manager.
//
// Returns:
//   - *Export: Export value containing the three collections
func (o *mdl) marshallObj() *Export {
	return &Export{
		Mod: o.mod,
		Pkg: o.pkg,
		Ent: o.ent,
	}
}

// unmarshallObj creates an Export value with initialized collections for
// deserialization.
//
// unmarshallObj builds an Export struct whose collections are initialized with
// the Empty constructor functions of the module, package, and entry types.
// The resulting value is populated by json.Unmarshal or cbor.Unmarshal before
// being applied to the manager via unmarshallApply.
//
// Returns:
//   - *Export: Export value with initialized collections, ready for unmarshaling
func (o *mdl) unmarshallObj() *Export {
	return &Export{
		Mod: audcol.New[audmod.Module](audmod.Empty),
		Pkg: audcol.New[audpkg.Package](audpkg.Empty),
		Ent: audcol.New[audent.Entry](audent.Empty),
	}
}

// unmarshallApply replaces the manager's collections with the collections from
// the deserialized Export value.
//
// unmarshallApply first checks that r is not nil. It then calls SetCollection
// on each of the three collections (modules, packages, entries) to replace the
// underlying map with a copy of the deserialized data. SetCollection returns
// false when the source collection is not a compatible *mdl[M] type, in which
// case an error is returned. The three collections are updated sequentially,
// not atomically: if the second or third call fails, the previously updated
// collection is not rolled back.
//
// Parameters:
//   - r: Export value containing the deserialized collections
//
// Returns:
//   - error: nil on success, or an error if r is nil or a SetCollection call fails
func (o *mdl) unmarshallApply(r *Export) error {
	if r == nil {
		return errors.New("invalid object")
	}

	if !o.mod.SetCollection(r.Mod) {
		return errors.New("invalid collection module")
	}

	if !o.pkg.SetCollection(r.Pkg) {
		return errors.New("invalid collection package")
	}

	if !o.ent.SetCollection(r.Ent) {
		return errors.New("invalid collection entry")
	}

	return nil
}

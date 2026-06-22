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

package entry

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/fxamacker/cbor/v2"
	audids "github.com/nabbar/auditor/pkg/data/id"
	audprm "github.com/nabbar/auditor/pkg/data/params"
	audpkg "github.com/nabbar/auditor/pkg/data/pkg"
	audrep "github.com/nabbar/auditor/pkg/data/reports"
	audsrc "github.com/nabbar/auditor/pkg/data/src"
	audsts "github.com/nabbar/auditor/pkg/data/status"
	audtps "github.com/nabbar/auditor/pkg/data/types"
)

const (
	modeJSON = iota + 1
	modeCBOR
)

// Export is the intermediate representation used during serialization and
// deserialization of an Entry, shared by all supported formats (JSON, CBOR).
//
// Each field corresponds to a property of the internal mdl model, expressed in
// a format that is suitable for encoding. The Src field is typed as any so
// that the source code can be serialized through its own Marshaler.
//
// Fields:
//   - Id: the unique identifier of the code entry.
//   - Pkg: the identifier of the package that contains the code entry.
//   - Name: the name of the code element.
//   - Code: the code type of the code element.
//   - Type: the type string of the code element.
//   - Src: the content of the source code, encoded as any to allow the source
//     to be serialized through its own Marshaler.
//   - Lang: the identifier of the language of the source code.
//   - Inputs: the input parameters of the code element, keyed by position.
//   - Outputs: the output parameters of the code element, keyed by position.
//   - Depends: the identifiers of the dependencies of the code element.
//   - Status: the lifecycle status of the code element.
//   - Sum: the summary of the code element.
//   - Rep: the reports of the code element, keyed by their name.
type Export struct {
	// Id is the unique identifier of the code entry.
	Id audids.ID `json:"id"`

	// Pkg is the identifier of the package that contains the code entry.
	Pkg audids.ID `json:"pkg"`

	// Name is the name of the code element.
	Name string `json:"name"`

	// Code is the code type of the code element.
	Code audtps.CodeType `json:"code"`

	// Type is the type string of the code element.
	Type string `json:"type"`

	// Src is the content of the source code, encoded as any to allow the source
	// to be serialized through its own Marshaler.
	Src any `json:"src"`

	// Lang is the identifier of the language of the source code.
	Lang string `json:"lang"`

	// Inputs holds the input parameters of the code element, keyed by position.
	Inputs map[int]any `json:"inputs"`

	// Outputs holds the output parameters of the code element, keyed by position.
	Outputs map[int]any `json:"outputs"`

	// Depends holds the identifiers of the dependencies of the code element.
	Depends []audids.ID `json:"depends"`

	// Status is the lifecycle status of the code element.
	Status audsts.Status `json:"status"`

	// Sum is the summary of the code element.
	Sum string `json:"summary"`

	// Rep holds the reports of the code element, keyed by their name.
	Rep map[string]audrep.Report `json:"reports"`
}

// fpg and feg are package-level function pointers used to resolve packages
// and entries by their identifiers on demand (New, Merge and the on-demand
// accessors); deserialization stores the identifiers as-is and resolves
// nothing. They are registered once during application initialization and are
// not protected by any mutex.
var (
	fpg func(id audids.ID) audpkg.Package
	feg func(id audids.ID) Entry
)

// RegisterGetPackage registers a function that retrieves a package by its
// identifier.
//
// This registration is required to resolve the package that contains a code
// entry: the identifier of the package is stored in the entry, and the package
// itself is resolved on demand through the registered resolver. It is also
// required by the New constructor.
//
// The registered function is expected to return the package that matches the
// given identifier, or nil when the package is unknown.
//
// Note:
//   - The resolver is a package-level variable that is not protected by any
//     mutex. It is expected to be registered once, during the initialization
//     of the application.
//   - When no resolver has been registered, the internal getPackage function
//     returns nil. As a consequence, New returns nil and GetPkg returns nil
//     when the package cannot be resolved.
//
// Parameters:
//   - f: A function that takes an audids.ID and returns the matching
//     audpkg.Package.
func RegisterGetPackage(f func(id audids.ID) audpkg.Package) {
	fpg = f
}

// RegisterGetEntry registers a function that retrieves an entry by its
// identifier.
//
// This registration is required to resolve the dependencies of a code entry:
// the dependencies are stored as identifiers, and they are resolved on demand
// through the registered resolver.
//
// The registered function is expected to return the entry that matches the
// given identifier, or nil when the entry is unknown.
//
// Note:
//   - The resolver is a package-level variable that is not protected by any
//     mutex. It is expected to be registered once, during the initialization
//     of the application.
//   - When no resolver has been registered, the internal getEntry function
//     returns nil. As a consequence, GetDepend skips entries that cannot be
//     resolved and returns only the entries that were successfully resolved.
//
// Parameters:
//   - f: A function that takes an audids.ID and returns the matching Entry.
func RegisterGetEntry(f func(id audids.ID) Entry) {
	feg = f
}

func getPackage(id audids.ID) audpkg.Package {
	if fpg != nil {
		return fpg(id)
	}
	return nil
}

func getEntry(id audids.ID) Entry {
	if feg != nil {
		return feg(id)
	}

	return nil
}

// MarshalJSON implements the json.Marshaler interface.
//
// It converts the internal state into an Export struct and marshals it to
// JSON. All properties of the entry are included: ID, package reference, name,
// code type, source, language, parameters, dependencies, status, summary, and
// reports.
func (o *mdl) MarshalJSON() ([]byte, error) {
	return json.Marshal(o.marshallObj())
}

// UnmarshalJSON implements the json.Unmarshaler interface.
//
// It decodes the JSON data into an Export struct and then applies the
// deserialized data to the internal state. The source code and the parameters
// are decoded through their own Unmarshaler implementations.
func (o *mdl) UnmarshalJSON(p []byte) error {
	var r = o.unmarshallObj()

	if e := json.Unmarshal(p, &r); e != nil {
		return e
	}

	return o.unmarshallApply(r, modeJSON)
}

// MarshalCBOR implements the cbor.Marshaler interface.
//
// It serializes the entry into CBOR (Concise Binary Object Representation) format,
// providing compact binary serialization suitable for efficient storage and
// transmission.
func (o *mdl) MarshalCBOR() ([]byte, error) {
	return cbor.Marshal(o.marshallObj())
}

// UnmarshalCBOR implements the cbor.Unmarshaler interface.
//
// It deserializes CBOR data into an Export struct and then applies the
// deserialized data to the internal state.
func (o *mdl) UnmarshalCBOR(p []byte) error {
	var r = o.unmarshallObj()

	if e := cbor.Unmarshal(p, &r); e != nil {
		return e
	}

	return o.unmarshallApply(r, modeCBOR)
}

// MarshalBinary implements the encoding.BinaryMarshaler interface.
//
// It delegates to MarshalCBOR, providing compact binary serialization of
// code entry data.
func (o *mdl) MarshalBinary() ([]byte, error) {
	return o.MarshalCBOR()
}

// UnmarshalBinary implements the encoding.BinaryUnmarshaler interface.
//
// It delegates to UnmarshalCBOR, deserializing binary data into a code entry
// structure.
func (o *mdl) UnmarshalBinary(p []byte) error {
	return o.UnmarshalCBOR(p)
}

// marshallObj creates an Export struct from the internal state of the entry
// for serialization.
//
// It copies all fields from the internal model into an Export struct that is
// suitable for encoding. The dependencies are copied from the internal slice
// into the Export.Depends slice. The input and output parameters are copied
// into the Export.Inputs and Export.Outputs maps, keyed by their position.
// When a parameter is nil, an empty audprm.Export{} is stored instead.
//
// The access is protected by a read lock.
//
// Returns:
//   - *Export: A pointer to an Export struct that holds the serialized
//     representation of the code entry.
func (o *mdl) marshallObj() *Export {
	o.mx.RLock()
	defer o.mx.RUnlock()

	res := &Export{
		Id:      o.id,
		Pkg:     o.pk,
		Name:    o.nm,
		Code:    o.tc,
		Type:    o.ts,
		Src:     o.src,
		Lang:    o.lng,
		Inputs:  make(map[int]any),
		Outputs: make(map[int]any),
		Depends: make([]audids.ID, len(o.dep)),
		Status:  o.sts,
		Sum:     o.sum,
		Rep:     make(map[string]audrep.Report, len(o.rep)),
	}

	copy(res.Depends, o.dep)
	maps.Copy(res.Rep, o.rep)

	for _, i := range slices.Sorted(maps.Keys(o.inp)) {
		if o.inp[i] == nil {
			res.Inputs[i] = audprm.Export{}
		} else {
			res.Inputs[i] = o.inp[i]
		}
	}

	for _, i := range slices.Sorted(maps.Keys(o.out)) {
		if o.out[i] == nil {
			res.Outputs[i] = audprm.Export{}
		} else {
			res.Outputs[i] = o.out[i]
		}
	}

	return res
}

// unmarshallObj creates an empty Export struct for deserialization.
//
// The Export struct is used as the target for decoding the serialized data.
//
// Returns:
//   - *Export: A pointer to an empty Export struct ready to receive deserialized data.
func (o *mdl) unmarshallObj() *Export {
	return &Export{}
}

// unmarshallApply applies the deserialized data from an Export struct to the
// internal state of the entry.
//
// The function performs the following steps:
//   - Validates that the input Export struct is not nil.
//   - Acquires the write lock of the mutex.
//   - Copies the basic fields: the identifier, the package identifier, the name,
//     the code type, the type string, the language, the status, the summary,
//     and the reports.
//   - Copies the identifiers of the dependencies.
//   - Decodes the source code content. For JSON mode (modeJSON), the source is
//     marshaled to JSON and then unmarshaled through the Source's Unmarshaler.
//     For CBOR mode, the same is done through the CBOR Unmarshaler.
//   - Decodes the input and output parameters in the same way, using the
//     appropriate Unmarshaler for each parameter.
//
// The dependencies are kept as identifiers: they are not resolved during
// deserialization, but on demand, through the resolver that has been registered
// with RegisterGetEntry.
//
// Parameters:
//   - v: A pointer to an Export struct that holds the deserialized data.
//   - mode: The serialization mode (modeJSON or modeCBOR), which determines
//     which Unmarshaler is used for the source code and the parameters.
//
// Returns:
//   - error: An error if the input is nil, or if the marshaling or
//     unmarshaling of the source code or parameters fails.
func (o *mdl) unmarshallApply(v *Export, mode uint8) error {
	if v == nil {
		return errors.New("invalid object")
	}

	o.mx.Lock()
	defer o.mx.Unlock()

	o.id = v.Id
	o.pk = v.Pkg
	o.nm = v.Name
	o.tc = v.Code
	o.ts = v.Type
	o.src = audsrc.Empty()
	o.lng = v.Lang
	o.dep = make([]audids.ID, len(v.Depends))
	o.sts = v.Status
	o.sum = v.Sum
	o.rep = v.Rep

	copy(o.dep, v.Depends)

	var src = audsrc.Empty()
	switch mode {
	case modeJSON:
		if p, e := json.Marshal(v.Src); e != nil {
			return e
		} else if i, k := src.(json.Unmarshaler); !k {
			return fmt.Errorf("invalid type: %T", i)
		} else if e = i.UnmarshalJSON(p); e != nil {
			return e
		}
	default:
		if p, e := cbor.Marshal(v.Src); e != nil {
			return e
		} else if i, k := src.(cbor.Unmarshaler); !k {
			return fmt.Errorf("invalid type: %T", i)
		} else if e = i.UnmarshalCBOR(p); e != nil {
			return e
		}
	}

	o.src = src

	var lpr = make(map[int]audprm.Params)
	for _, i := range slices.Sorted(maps.Keys(v.Inputs)) {
		if v.Inputs[i] == nil {
			lpr[i] = nil
			continue
		}

		var prm = audprm.Empty()

		switch mode {
		case modeJSON:
			if p, e := json.Marshal(v.Inputs[i]); e != nil {
				return e
			} else if a, k := prm.(json.Unmarshaler); !k {
				return fmt.Errorf("invalid type: %T", i)
			} else if e = a.UnmarshalJSON(p); e != nil {
				return e
			}
		default:
			if p, e := cbor.Marshal(v.Inputs[i]); e != nil {
				return e
			} else if a, k := prm.(cbor.Unmarshaler); !k {
				return fmt.Errorf("invalid type: %T", i)
			} else if e = a.UnmarshalCBOR(p); e != nil {
				return e
			}
		}

		lpr[i] = prm
	}

	if len(lpr) > 0 {
		o.inp = make(map[int]audprm.Params, len(lpr))
		maps.Copy(o.inp, lpr)
	} else {
		o.inp = nil
	}

	lpr = make(map[int]audprm.Params)
	for _, i := range slices.Sorted(maps.Keys(v.Outputs)) {
		if v.Outputs[i] == nil {
			lpr[i] = nil
			continue
		}

		var prm = audprm.Empty()

		switch mode {
		case modeJSON:
			if p, e := json.Marshal(v.Outputs[i]); e != nil {
				return e
			} else if a, k := prm.(json.Unmarshaler); !k {
				return fmt.Errorf("invalid type: %T", i)
			} else if e = a.UnmarshalJSON(p); e != nil {
				return e
			}
		default:
			if p, e := cbor.Marshal(v.Outputs[i]); e != nil {
				return e
			} else if a, k := prm.(cbor.Unmarshaler); !k {
				return fmt.Errorf("invalid type: %T", i)
			} else if e = a.UnmarshalCBOR(p); e != nil {
				return e
			}
		}

		lpr[i] = prm
	}

	if len(lpr) > 0 {
		o.out = make(map[int]audprm.Params, len(lpr))
		maps.Copy(o.out, lpr)
	} else {
		o.out = nil
	}

	return nil
}

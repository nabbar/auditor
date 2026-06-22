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

package params

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"github.com/fxamacker/cbor/v2"
	audtps "github.com/nabbar/auditor/pkg/data/types"
)

// Export represents a structured export object for serialization of parameter configurations.
//
// This struct defines the fields that will be serialized across different formats
// (JSON, CBOR). It is used as an intermediate representation during marshaling
// and unmarshaling operations.
//
// Fields:
//   - Name: The name of the parameter configuration.
//   - Package: The external package of the parameter configuration.
//   - Code: The code type (audtps.CodeType) representing the category or classification.
//   - Type: The type string providing additional contextual information.
//   - Sum: The summary or description of the parameter configuration.
//   - Input: A map keyed by integer index, containing nested Export objects for input parameter configurations.
//   - Output: A map keyed by integer index, containing nested Export objects for output parameter configurations.
type Export struct {
	// Name represents the name of the parameter configuration.
	Name string `json:"name"`

	// Package represents the external package of the parameter configuration.
	Package string `json:"package"`

	// Code represents the code type associated with this parameter configuration.
	Code audtps.CodeType `json:"code"`

	// Type represents the specific type string for the code type.
	Type string `json:"type"`

	// Sum represents the summary or description of this parameter configuration.
	Sum string `json:"summary"`

	// Input represents the map of input parameter configurations, keyed by index.
	Input map[int]Export `json:"input"`

	// Output represents the map of output parameter configurations, keyed by index.
	Output map[int]Export `json:"output"`
}

// MarshalJSON implements the json.Marshaler interface.
//
// This method serializes the parameter configuration into JSON format by first
// converting it to an Export struct via marshallObj and then marshaling that struct.
//
// Returns:
//   - []byte: The serialized JSON representation of the parameter configuration.
//   - error: Any error encountered during serialization, or nil on success.
func (o *mdl) MarshalJSON() ([]byte, error) {
	return json.Marshal(o.marshallObj())
}

// UnmarshalJSON implements the json.Unmarshaler interface.
//
// This method deserializes JSON data into a parameter configuration. It first creates
// an intermediate Export struct via unmarshallObj, unmarshals the JSON into it, and then
// applies the values to the receiver's fields via unmarshallApply.
//
// Parameters:
//   - p: The JSON byte slice to deserialize.
//
// Returns:
//   - error: Any error encountered during deserialization, or nil on success.
func (o *mdl) UnmarshalJSON(p []byte) error {
	var r = o.unmarshallObj()

	if e := json.Unmarshal(p, &r); e != nil {
		return e
	}

	return o.unmarshallApply(r)
}

// MarshalCBOR implements CBOR marshaling using the fxamacker/cbor library.
//
// This method serializes the parameter configuration into CBOR (Concise Binary Object Representation)
// format. CBOR is a binary serialization format that is more efficient than JSON for machine-to-machine
// communication. The method uses the fxamacker/cbor library to perform the encoding, producing compact
// binary data while maintaining human readability when decoded.
//
// See also: github.com/fxamacker/cbor
//
// Returns:
//   - []byte: The serialized CBOR representation of the parameter configuration.
//   - error: Any error encountered during serialization, or nil on success.
func (o *mdl) MarshalCBOR() ([]byte, error) {
	return cbor.Marshal(o.marshallObj())
}

// UnmarshalCBOR implements CBOR unmarshaling using the fxamacker/cbor library.
//
// This method deserializes binary CBOR data into a parameter configuration. It first
// creates an intermediate Export struct via unmarshallObj, unmarshals the CBOR data
// into it, and then applies the values to the receiver's fields via unmarshallApply.
//
// See also: github.com/fxamacker/cbor
//
// Parameters:
//   - p: The CBOR byte slice to deserialize.
//
// Returns:
//   - error: Any error encountered during deserialization, or nil on success.
func (o *mdl) UnmarshalCBOR(p []byte) error {
	var r = o.unmarshallObj()

	if e := cbor.Unmarshal(p, &r); e != nil {
		return e
	}

	return o.unmarshallApply(r)
}

// MarshalBinary implements the encoding.BinaryMarshaler interface.
//
// This method provides the binary serialization of the parameter
// configurations, using the CBOR encoding. It serves as a bridge between the
// standard Go binary marshaler interface and the CBOR implementation. The
// method delegates to MarshalCBOR for the actual serialization, which ensures
// a consistent behaviour across the different serialization formats.
//
// Example usage:
//
//	params := New("string", audtps.EntryPrimitive)
//	data, err := params.MarshalBinary()
//	if err != nil {
//	    // handle error
//	}
//	// data can be stored or transmitted in the binary format
//
// Returns:
//   - []byte: The serialized binary representation of the parameter
//     configuration.
//   - error: Any error encountered during the serialization, or nil on
//     success.
func (o *mdl) MarshalBinary() ([]byte, error) {
	return o.MarshalCBOR()
}

// UnmarshalBinary implements the encoding.BinaryUnmarshaler interface.
//
// This method provides the binary deserialization of the parameter
// configurations, using the CBOR decoding. It serves as a bridge between the
// standard Go binary unmarshaler interface and the CBOR implementation. The
// method delegates to UnmarshalCBOR for the actual deserialization, which
// ensures a consistent behaviour across the different serialization formats.
//
// Example usage:
//
//	var params Params = Empty()
//	if err := params.UnmarshalBinary(data); err != nil {
//	    // handle error
//	}
//
// Parameters:
//   - p: The binary byte slice to deserialize.
//
// Returns:
//   - error: Any error encountered during the deserialization, or nil on
//     success.
func (o *mdl) UnmarshalBinary(p []byte) error {
	return o.UnmarshalCBOR(p)
}

// marshallObj creates a structured export object for serialization.
//
// This helper function converts the receiver's internal state into an Export struct
// that can be serialized by JSON or CBOR marshalers. It acquires the receiver's mutex
// lock to ensure thread-safe access to the internal fields.
//
// For nested input and output parameter configurations, the function iterates over
// the maps in sorted key order. If a nested Params value is nil, an empty Export{} is
// stored. If it is a *mdl, the function recursively calls marshallObj on it and stores
// the result. If it is neither nil nor *mdl, the entry is skipped.
//
// Returns:
//   - *Export: A pointer to an Export struct representing the serialized parameter configuration.
func (o *mdl) marshallObj() *Export {
	o.mx.RLock()
	defer o.mx.RUnlock()

	res := &Export{
		Name:    o.nm,
		Package: o.pk,
		Code:    o.tc,
		Type:    o.ts,
		Sum:     o.sm,
		Input:   make(map[int]Export),
		Output:  make(map[int]Export),
	}

	if len(o.inp) > 0 {
		for _, i := range slices.Sorted(maps.Keys(o.inp)) {
			if o.inp[i] == nil {
				res.Input[i] = Export{}
				continue
			}

			m, k := o.inp[i].(*mdl)

			if !k {
				continue
			}

			if r := m.marshallObj(); r != nil {
				res.Input[i] = *r
			}
		}
	}

	if len(o.out) > 0 {
		for _, i := range slices.Sorted(maps.Keys(o.out)) {
			if o.out[i] == nil {
				res.Output[i] = Export{}
				continue
			}

			m, k := o.out[i].(*mdl)

			if !k {
				continue
			}

			if r := m.marshallObj(); r != nil {
				res.Output[i] = *r
			}
		}
	}

	return res
}

// unmarshallObj creates an intermediate structure for deserialization.
//
// This helper function returns a new empty Export struct that will be populated
// with data during the unmarshaling process.
//
// Returns:
//   - *Export: A pointer to an empty Export struct for receiving deserialized data.
func (o *mdl) unmarshallObj() *Export {
	return &Export{}
}

// unmarshallApply applies deserialized data to the receiver's fields.
//
// This helper function takes the intermediate Export struct populated during
// unmarshaling and copies its values into the receiver's internal fields. It
// acquires the receiver's mutex lock to ensure thread-safe access.
//
// For nested input and output parameter configurations, the function iterates
// over the maps in sorted key order. For each entry, it creates a new *mdl,
// recursively applies the nested Export data to it, and stores the result in
// the receiver's map. If the nested parameter is empty (IsEmpty returns true),
// nil is stored instead.
//
// Parameters:
//   - v: The Export struct containing deserialized data to apply.
//
// Returns:
//   - error: Any error encountered during the application of deserialized data, or nil on success.
//     Returns an error if the input is nil.
func (o *mdl) unmarshallApply(v *Export) error {
	if v == nil {
		return errors.New("invalid object")
	}

	o.mx.Lock()
	defer o.mx.Unlock()

	o.nm = v.Name
	o.pk = v.Package
	o.tc = v.Code
	o.ts = v.Type
	o.sm = v.Sum
	o.inp = make(map[int]Params)
	o.out = make(map[int]Params)

	if len(v.Input) > 0 {
		for _, i := range slices.Sorted(maps.Keys(v.Input)) {
			var (
				p = &mdl{}
				m = v.Input[i]
			)

			if e := p.unmarshallApply(&m); e != nil {
				return e
			}

			if p.IsEmpty() {
				o.inp[i] = nil
			} else {
				o.inp[i] = p
			}
		}
	}

	if len(v.Output) > 0 {
		for _, i := range slices.Sorted(maps.Keys(v.Output)) {
			var (
				p = &mdl{}
				m = v.Output[i]
			)

			if e := p.unmarshallApply(&m); e != nil {
				return e
			}

			if p.IsEmpty() {
				o.out[i] = nil
			} else {
				o.out[i] = p
			}
		}
	}

	return nil
}

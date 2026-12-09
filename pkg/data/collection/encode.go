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
	"encoding/json"
	"fmt"

	"github.com/fxamacker/cbor/v2"
	audids "github.com/nabbar/auditor/pkg/data/id"
)

const (
	modeJSON = iota + 1
	modeCBOR
)

// MarshalJSON implements the json.Marshaler interface for the mdl struct.
//
// MarshalJSON serializes the underlying map o.l into JSON format. The map keys
// (audids.ID) become the JSON object keys, and each model instance is serialized
// by its own MarshalJSON implementation. MarshalJSON acquires a shared read lock
// before accessing the map.
func (o *mdl[M]) MarshalJSON() ([]byte, error) {
	o.m.RLock()
	defer o.m.RUnlock()

	return json.Marshal(o.l)
}

// UnmarshalJSON implements the json.Unmarshaler interface for the mdl struct.
//
// UnmarshalJSON deserializes JSON data into the underlying map. It parses the
// input into a temporary map[audids.ID]any, then for each value it marshals it
// back to JSON and feeds it to the model's own UnmarshalJSON, ensuring the value
// is reconstructed as the correct concrete type. UnmarshalJSON acquires an
// exclusive write lock before modifying the map.
func (o *mdl[M]) UnmarshalJSON(p []byte) error {
	var r = make(map[audids.ID]any)

	if e := json.Unmarshal(p, &r); e != nil {
		return e
	}

	return o.unmarshallApply(r, modeJSON)
}

// MarshalCBOR implements the cbor.Marshaler interface for the mdl struct.
//
// MarshalCBOR serializes the underlying map o.l into CBOR format. The map keys
// (audids.ID) become the CBOR map keys, and each model instance is serialized
// by its own MarshalCBOR implementation. MarshalCBOR acquires a shared read lock
// before accessing the map.
func (o *mdl[M]) MarshalCBOR() ([]byte, error) {
	o.m.RLock()
	defer o.m.RUnlock()

	return cbor.Marshal(o.l)
}

// UnmarshalCBOR implements the cbor.Unmarshaler interface for the mdl struct.
//
// UnmarshalCBOR deserializes CBOR data into the underlying map. It parses the
// input into a temporary map[audids.ID]any, then for each value it marshals it
// back to CBOR and feeds it to the model's own UnmarshalCBOR, ensuring the value
// is reconstructed as the correct concrete type. UnmarshalCBOR acquires an
// exclusive write lock before modifying the map.
func (o *mdl[M]) UnmarshalCBOR(p []byte) error {
	var r = make(map[audids.ID]any)

	if e := cbor.Unmarshal(p, &r); e != nil {
		return e
	}

	return o.unmarshallApply(r, modeCBOR)
}

// MarshalBinary implements the encoding.BinaryMarshaler interface for the
// mdl struct.
//
// MarshalBinary delegates to MarshalCBOR to provide a compact binary
// serialization of the model data.
func (o *mdl[M]) MarshalBinary() ([]byte, error) {
	return o.MarshalCBOR()
}

// UnmarshalBinary implements the encoding.BinaryUnmarshaler interface for the
// mdl struct.
//
// UnmarshalBinary delegates to UnmarshalCBOR to reconstruct model data from a
// binary (CBOR-encoded) byte slice. UnmarshalBinary acquires an exclusive write
// lock before modifying the map.
func (o *mdl[M]) UnmarshalBinary(p []byte) error {
	return o.UnmarshalCBOR(p)
}

// unmarshallApply reconstructs model instances from a deserialized map.
//
// unmarshallApply iterates over the entries in r and, for each entry, creates a
// new instance via the constructor n, then re-encodes the value to the specified
// format (JSON or CBOR) and feeds it to the model's own Unmarshaler. This two-
// step process ensures the value is reconstructed as the correct concrete type.
// unmarshallApply acquires an exclusive write lock before modifying the map.
func (o *mdl[M]) unmarshallApply(r map[audids.ID]any, mode int) error {
	o.m.Lock()
	defer o.m.Unlock()

	for id, val := range r {
		var m = o.n()

		switch mode {
		case modeJSON:
			if p, e := json.Marshal(val); e != nil {
				return e
			} else if v, k := any(m).(json.Unmarshaler); !k {
				return fmt.Errorf("invalid type: %T", v)
			} else if e = v.UnmarshalJSON(p); e != nil {
				return e
			}
		default:
			if p, e := cbor.Marshal(val); e != nil {
				return e
			} else if v, k := any(m).(cbor.Unmarshaler); !k {
				return fmt.Errorf("invalid type: %T", v)
			} else if e = v.UnmarshalCBOR(p); e != nil {
				return e
			}
		}

		o.l[id] = m
	}

	return nil
}

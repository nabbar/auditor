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

package src

import (
	"encoding/json"

	"github.com/fxamacker/cbor/v2"
)

// MarshalJSON implements the json.Marshaler interface.
//
// It acquires a read lock on o.m via RLock and defers RUnlock to ensure safe
// concurrent access. It then serializes the hex-encoded string stored in o.d
// by calling json.Marshal on it. The returned []byte is a valid JSON encoding
// of the hex string.
//
// Example:
//
//	source := New([]byte("Hello, World!"))
//	jsonData, err := source.MarshalJSON()
//	if err != nil {
//	    // Handle error
//	}
//	fmt.Println(string(jsonData)) // Output: "\"48656c6c6f2c20576f726c6421\""
func (o *mdl) MarshalJSON() ([]byte, error) {
	o.m.RLock()
	defer o.m.RUnlock()

	return json.Marshal(o.d)
}

// UnmarshalJSON implements the json.Unmarshaler interface.
//
// It first unmarshals the input byte slice into a temporary string r. If the
// JSON input is not a valid string, the error from json.Unmarshal is returned.
// On success, it acquires a write lock on o.m via Lock and defers Unlock, then
// assigns r to o.d.
//
// Example:
//
//	source := Empty()
//	if err := json.Unmarshal([]byte(`"48656c6c6f2c20576f726c6421"`), &source); err != nil {
//	    // handle the error
//	}
//	// The source now contains the decoded content
func (o *mdl) UnmarshalJSON(p []byte) error {
	var r string

	if e := json.Unmarshal(p, &r); e != nil {
		return e
	}

	o.m.Lock()
	defer o.m.Unlock()

	o.d = r

	return nil
}

// MarshalCBOR implements the CBOR marshaling with the fxamacker/cbor
// library.
//
// It acquires a read lock on o.m via RLock and defers RUnlock to ensure safe
// concurrent access. It then serializes the hex-encoded string stored in o.d
// into CBOR binary format by calling cbor.Marshal on it. The returned []byte
// is a valid CBOR encoding of the hex string.
//
// See also: github.com/fxamacker/cbor
//
// Example:
//
//	source := New([]byte("Hello, World!"))
//	cborData, err := source.MarshalCBOR()
//	if err != nil {
//	    // Handle error
//	}
//	fmt.Printf("%x\n", cborData) // Output: 781a3438363536633663366632633230353736663732366336343231
func (o *mdl) MarshalCBOR() ([]byte, error) {
	o.m.RLock()
	defer o.m.RUnlock()

	return cbor.Marshal(o.d)
}

// UnmarshalCBOR implements the CBOR unmarshaling with the fxamacker/cbor
// library.
//
// It first unmarshals the input byte slice into a temporary string r using
// cbor.Unmarshal. If the CBOR input cannot be decoded as a string, the error
// is returned. On success, it acquires a write lock on o.m via Lock and defers
// Unlock, then assigns r to o.d.
//
// See also: github.com/fxamacker/cbor
//
// Example:
//
//	source := Empty()
//	cborData := []byte{0x78, 0x1a, 0x34, 0x38, 0x36, 0x35, 0x36, 0x63, 0x36, 0x63, 0x36, 0x66, 0x32, 0x63, 0x32, 0x30, 0x35, 0x37, 0x36, 0x66, 0x37, 0x32, 0x36, 0x63, 0x36, 0x34, 0x32, 0x31}
//	if err := source.UnmarshalCBOR(cborData); err != nil {
//	    // handle the error
//	}
//	// The source now contains the decoded content
func (o *mdl) UnmarshalCBOR(p []byte) error {
	var r string

	if e := cbor.Unmarshal(p, &r); e != nil {
		return e
	}

	o.m.Lock()
	defer o.m.Unlock()

	o.d = r

	return nil
}

// MarshalBinary implements the encoding.BinaryMarshaler interface.
//
// It delegates to MarshalCBOR, so the binary serialization format is CBOR.
// This satisfies the encoding.BinaryMarshaler interface without introducing a
// separate binary encoding.
//
// Example:
//
//	source := New([]byte("Hello, World!"))
//	binaryData, err := source.MarshalBinary()
//	if err != nil {
//	    // Handle error
//	}
//	// binaryData can be stored or transmitted in compact binary format
func (o *mdl) MarshalBinary() ([]byte, error) {
	return o.MarshalCBOR()
}

// UnmarshalBinary implements the encoding.BinaryUnmarshaler interface.
//
// It delegates to UnmarshalCBOR, so the binary deserialization format is CBOR.
// This satisfies the encoding.BinaryUnmarshaler interface without introducing a
// separate binary encoding.
//
// Example:
//
//	source := Empty()
//	binaryData := []byte{0x78, 0x1a, 0x34, 0x38, 0x36, 0x35, 0x36, 0x63, 0x36, 0x63, 0x36, 0x66, 0x32, 0x63, 0x32, 0x30, 0x35, 0x37, 0x36, 0x66, 0x37, 0x32, 0x36, 0x63, 0x36, 0x34, 0x32, 0x31}
//	if err := source.UnmarshalBinary(binaryData); err != nil {
//	    // handle the error
//	}
//	// The source now contains the decoded content
func (o *mdl) UnmarshalBinary(p []byte) error {
	return o.UnmarshalCBOR(p)
}

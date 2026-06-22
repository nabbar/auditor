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
	"encoding"
	"encoding/hex"
	"encoding/json"
	"sync"

	"github.com/fxamacker/cbor/v2"
)

// Source represents the interface for handling source code content.
//
// The Source interface provides a unified way to work with source code content
// regardless of the serialization format used. It embeds the JSON and CBOR
// marshaler/unmarshaler interfaces, as well as the binary marshaler/unmarshaler
// interfaces, so that a Source value can be serialized into JSON, CBOR, or raw
// binary data.
//
// The internal representation is a hexadecimal-encoded string, which allows
// arbitrary binary content to be safely stored and transmitted through
// text-based formats.
type Source interface {
	json.Marshaler
	json.Unmarshaler
	cbor.Marshaler
	cbor.Unmarshaler
	encoding.BinaryMarshaler
	encoding.BinaryUnmarshaler

	// IsEmpty checks whether the source content is empty or invalid.
	//
	// It returns true when the internal hex-encoded string is empty or cannot be
	// decoded by hex.DecodeString. A hex.DecodeString error indicates that the
	// stored hex string contains invalid characters.
	//
	// Returns:
	//   - true if the source content is empty or the hex decoding fails
	//   - false if the source contains valid, non-empty content
	IsEmpty() bool

	// IsEqual compares this source with another source for equality.
	//
	// It returns true when both sources contain identical decoded byte content.
	// The comparison is performed at the decoded byte level: both sources are
	// decoded from their internal hex-encoded representation and the resulting
	// byte slices are compared with slices.Compare.
	//
	// If either source is empty (as determined by IsEmpty) or if the hex
	// decoding fails for either source, the method returns false.
	//
	// Parameters:
	//   - other: another Source instance to compare against
	//
	// Returns:
	//   - true if both sources contain identical decoded content
	//   - false if either source is empty, decoding fails, or the content differs
	IsEqual(Source) bool

	// Merge copies the content from another source into this source.
	//
	// It performs a type assertion on the argument to *mdl. If the assertion
	// succeeds and the argument is not nil, the hex-encoded content of the
	// argument is copied to this source. If the content is already identical,
	// the copy is skipped but the method still returns true. The implementation
	// acquires a write lock on o.m via Lock to ensure safe concurrent access.
	//
	// Parameters:
	//   - a: the value to merge from; must be of type *mdl
	//
	// Returns:
	//   - true if the argument is a non-nil *mdl, regardless of whether the
	//     content was actually changed
	//   - false if the argument is not of type *mdl or is nil
	Merge(any) bool

	// Get retrieves the decoded source content as a byte slice.
	//
	// It acquires a read lock on o.m via RLock to ensure safe concurrent access,
	// then decodes the internal hex-encoded string using hex.DecodeString and
	// returns the resulting byte slice. If the hex string contains invalid
	// characters, hex.DecodeString returns a non-nil error.
	//
	// Returns:
	//   - []byte: the decoded source content; may be empty if the original
	//     content was empty
	//   - error: nil on success, or a non-nil error if the hex decoding fails
	Get() ([]byte, error)
}

// New creates a new Source instance from raw byte data.
//
// It encodes the provided byte slice into a hexadecimal string using
// hex.EncodeToString and wraps it in a new mdl instance. The hex encoding
// doubles the size of the original data but allows binary content to be
// safely stored and transmitted through text-based formats.
//
// Parameters:
//   - data: the raw byte data to encode and wrap in a Source instance
//
// Returns:
//   - Source: a new Source instance containing the hex-encoded data
//
// Example:
//
//	source := New([]byte("Hello, World!"))
func New(data []byte) Source {
	return &mdl{
		m: sync.RWMutex{},
		d: hex.EncodeToString(data),
	}
}

// Empty returns an empty Source instance.
//
// It creates a new mdl with an empty hex-encoded string. The returned Source
// is suitable as a placeholder or for testing. IsEmpty() will return true
// for the value returned by this function.
func Empty() Source {
	return &mdl{
		m: sync.RWMutex{},
		d: "",
	}
}

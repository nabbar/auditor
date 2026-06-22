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

// Package src provides the model and interface for source code content handled
// by the auditor.
//
// A Source wraps a source file's raw byte content and stores it as a
// hexadecimal-encoded string internally. This encoding ensures that any binary
// data remains safe to store and to exchange through text-based formats such as
// JSON or CBOR, without risk of corruption or encoding conflicts. Each byte is
// represented as two ASCII hex characters, so the internal string has a length
// double the original byte count. This trade increases memory usage in exchange
// for safe, format-agnostic storage.
//
// The internal representation is a string field named d (declared on the
// unexported type mdl). The caller never accesses this field directly; all
// operations go through the Source interface methods. Concurrent access to the
// internal data is guarded by a sync.RWMutex: read operations acquire RLock/
// RUnlock, and write operations acquire Lock/Unlock.
//
// # Public API
//
// The package exposes the following public elements:
//
//   - Source: the interface that defines the contract for source content. It
//     embeds the marshaler/unmarshaler interfaces for JSON (json.Marshaler,
//     json.Unmarshaler), CBOR (cbor.Marshaler, cbor.Unmarshaler from
//     github.com/fxamacker/cbor/v2), and binary marshaling
//     (encoding.BinaryMarshaler, encoding.BinaryUnmarshaler). It also declares
//     four domain methods: IsEmpty, IsEqual, Merge, and Get.
//
//   - New(data []byte): the constructor that creates a Source from raw bytes.
//     The input is hex-encoded via hex.EncodeToString and stored internally.
//     The caller may pass any sequence of bytes, including NUL bytes or
//     non-UTF-8 data. The returned Source is backed by the internal concrete
//     type mdl.
//
//   - Empty(): a convenience constructor that returns a Source pre-initialized
//     with empty content (an empty hex string). The returned Source is
//     suitable as a placeholder or for testing. IsEmpty() will return true
//     for the value returned by this function.
//
// # Source Interface
//
// The Source interface declares four domain behaviors:
//
//   - Get() ([]byte, error): returns the raw decoded content. The internal
//     hex string is decoded back to bytes using hex.DecodeString. A non-nil
//     error indicates that the stored hex data is malformed and cannot be
//     decoded. The caller is responsible for handling any decode error. The
//     implementation acquires a read lock (RLock/RUnlock) on the internal
//     mutex to ensure safe concurrent access.
//
//   - IsEmpty() bool: returns true if the source holds no data or if decoding
//     the hex string fails. It delegates to Get internally and considers the
//     source empty when the decoded byte slice is zero-length or when an error
//     is returned. Because it calls Get, a read lock is acquired.
//
//   - IsEqual(Source) bool: compares this source with another by decoding both
//     and performing a byte-level comparison via slices.Compare. If either side
//     is empty (as determined by IsEmpty) or cannot be decoded, false is
//     returned. The comparison is exact at the byte level: two sources are
//     equal if and only if their decoded byte content is identical. Each Get
//     call acquires a read lock.
//
//   - Merge(any) bool: copies the hex-encoded content from another source into
//     the receiver. The argument must be of the internal concrete type *mdl
//     (the type returned by New and Empty). If the argument is not of type
//     *mdl or is nil, the method returns false. If the content is already
//     identical, the copy is skipped but the method still returns true. A
//     merge with identical content is effectively a no-op. Returns true on
//     success, false if the argument is not a valid *mdl or is nil. The
//     implementation acquires a write lock (Lock/Unlock) on the internal mutex
//     to ensure safe concurrent access.
//
//   Important: Merge performs a type assertion to *mdl, not to Source. This
//   means that only sources created by New or Empty (which return *mdl) can
//   be merged. Any other implementation of Source that does not use *mdl
//   cannot be used as the argument to Merge.
//
// # Serialization
//
// The internal model implements the marshaler and unmarshaler contracts for
// multiple formats. The data serialized is always the hex-encoded string
// (the internal representation), so that the original content can be
// reconstructed faithfully after deserialization.
//
// The supported formats are:
//
//   - JSON: the hex string is serialized as a JSON string value via
//     json.Marshal and can be unmarshaled back from the same form via
//     json.Unmarshal. The serialized output is a JSON string containing the
//     hex-encoded data. For example, New([]byte("Hello")) produces a JSON
//     string value of "48656c6c6f". MarshalJSON acquires a read lock
//     (RLock/RUnlock); UnmarshalJSON acquires a write lock (Lock/Unlock).
//
//   - CBOR: the hex string is serialized as a CBOR text string via
//     cbor.Marshal and can be unmarshaled back via cbor.Unmarshal. CBOR
//     provides a compact binary serialization that is smaller than JSON while
//     remaining compatible with various systems. The fxamacker/cbor library
//     (github.com/fxamacker/cbor/v2) is used for a robust and standardized
//     CBOR implementation. MarshalCBOR acquires a read lock (RLock/RUnlock);
//     UnmarshalCBOR acquires a write lock (Lock/Unlock).
//
//   - Binary: MarshalBinary and UnmarshalBinary delegate to MarshalCBOR and
//     UnmarshalCBOR respectively, providing a compact binary representation
//     suitable for efficient storage or network transmission. These methods
//     implement the encoding.BinaryMarshaler and
//     encoding.BinaryUnmarshaler interfaces. The lock behavior follows that
//     of the delegated CBOR methods.
//
//   Note: YAML and TOML are not supported by this package. The Source
//   interface does not embed any YAML or TOML marshaler/unmarshaler
//   interfaces.
//
// # Data Flow
//
// The source content flows through the package as follows:
//
//   1. Ingestion: New(data []byte) receives raw bytes and encodes them to a
//      hex string via hex.EncodeToString. The resulting string is the sole
//      persistent representation inside the model. Empty() creates a Source
//      with an empty hex string. Both constructors initialize a sync.RWMutex
//      to guard concurrent access to the internal data.
//
//   2. Storage and exchange: the hex string can be serialized to any supported
//      format (JSON, CBOR, or binary). Because it is a plain ASCII string, it
//      can be embedded safely in any text-based interchange format or
//      database. Read operations (MarshalJSON, MarshalCBOR, MarshalBinary)
//      acquire RLock/RUnlock; write operations (UnmarshalJSON, UnmarshalCBOR,
//      UnmarshalBinary) acquire Lock/Unlock.
//
//   3. Retrieval: Get() decodes the hex string back to raw bytes via
//      hex.DecodeString, returning the original content. The caller is
//      responsible for handling any decode error. Get acquires RLock/RUnlock.
//
//   4. Comparison: IsEqual(Source) decodes both sides and compares the byte
//      slices directly using slices.Compare. IsEmpty() checks whether
//      decoding fails or yields zero bytes. Both call Get, which acquires
//      RLock/RUnlock.
//
//   5. Merge: Merge(any) overwrites the receiver's hex string with the source's
//      hex string when the source is of the expected concrete type (*mdl) and
//      the content differs. If the content is identical, the copy is skipped.
//      Merge acquires Lock/Unlock.
//
// # Example
//
//	import "github.com/nabbar/auditor/pkg/data/src"
//
//	// Create a source from raw bytes
//	source := src.New([]byte("Hello, World!"))
//
//	// Retrieve the decoded content
//	data, err := source.Get()
//	if err != nil {
//	    log.Fatal(err)
//	}
//	_ = data // []byte{72, 101, 108, 108, 111, ...}
//
//	// Serialize to JSON
//	encoded, err := source.MarshalJSON()
//	_ = encoded // []byte(`"48656c6c6f2c20576f726c6421"`)
//
//	// Serialize to CBOR (compact binary format)
//	cborData, err := source.MarshalCBOR()
//	_ = cborData
//
//	// Serialize to binary (delegates to CBOR internally)
//	binaryData, err := source.MarshalBinary()
//	_ = binaryData
//
//	// Compare with another source
//	source2 := src.New([]byte("Hello, World!"))
//	_ = source.IsEqual(source2) // true
//
//	// Check for empty source
//	_ = src.Empty().IsEmpty() // true
//
//	// Merge sources
//	source.Merge(source2) // true

package src

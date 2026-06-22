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

// Package apitype defines the API type enumeration and related utilities for
// identifying, converting, and interacting with different AI/LLM API providers.
//
// The package provides a unified interface to construct HTTP requests and process
// HTTP responses across multiple LLM backends: Ollama, OpenAI, GitHub Copilot,
// Anthropic, Google Gemini, and Mistral. Each backend has its own request/response
// structure, but the package abstracts these differences behind a common ApiType
// enumeration and the Request/Response methods on ApiType.
//
// The package also includes a token estimation heuristic (EstimateToken) that
// approximates the number of tokens in a byte buffer without requiring access
// to the actual tokenizer of each provider.
//
// Serialization is supported via JSON (MarshalJSON/UnmarshalJSON), CBOR
// (MarshalCBOR/UnmarshalCBOR), and binary (MarshalBinary/UnmarshalBinary)
// interfaces, making ApiType compatible with Go's standard marshaling
// infrastructure.
package apitype

import (
	"encoding/json"
	"strings"

	"github.com/fxamacker/cbor/v2"
)

// MarshalJSON implements the json.Marshaler interface. It serializes the
// ApiType value into a JSON string representation using the lowercased output
// of String() (e.g., "ollama", "openai", "anthropic"). This ensures that the
// serialized value is human-readable and compatible with JSON-based APIs and
// configuration systems that expect a string rather than a numeric value.
//
// Returns:
//   - []byte: The JSON-encoded representation of the ApiType
//   - error: Any error that occurred during marshaling
func (o ApiType) MarshalJSON() ([]byte, error) {
	return json.Marshal(strings.ToLower(o.String()))
}

// UnmarshalJSON implements the json.Unmarshaler interface. It deserializes a
// JSON representation back into an ApiType value. It accepts both string
// representations (e.g., "ollama", "openai") and numeric values representing
// the underlying uint8 of the API type. The parsing strategy is:
//
//  1. Try to unmarshal as a string. If successful and non-empty, call Parse().
//  2. If string unmarshaling fails, try to unmarshal as a uint8 and call
//     ParseUint8().
//  3. If both attempts fail, return the error from the second attempt.
//
// Parameters:
//   - p: The JSON-encoded data to be unmarshaled
//
// Returns:
//   - error: Any error that occurred during unmarshaling
func (o *ApiType) UnmarshalJSON(p []byte) error {
	var (
		s string
		i uint8
	)

	// Attempt to unmarshal as a string first. If the JSON value is a string
	// and it is non-empty, parse it using Parse() which handles case-insensitive
	// matching and falls back to ApiOllama for unknown strings.
	if e := json.Unmarshal(p, &s); e == nil && s != "" {
		*o = Parse(s)
		return nil
	}

	// If string unmarshaling failed, attempt to unmarshal as a uint8. This
	// handles the case where the JSON value is a number representing the
	// ApiType's underlying uint8 value.
	if e := json.Unmarshal(p, &i); e != nil {
		return e
	}

	*o = ParseUint8(i)
	return nil
}

// MarshalCBOR implements CBOR marshaling using the fxamacker/cbor library.
// It serializes the ApiType value into a CBOR (Concise Binary Object
// Representation) format. CBOR is a binary serialization format that provides
// compact encoding while maintaining compatibility with JSON-like structures.
// The serialization uses the lowercased string representation of the ApiType
// for efficient binary encoding.
//
// Returns:
//   - []byte: The CBOR-encoded representation of the ApiType
//   - error: Any error that occurred during marshaling
func (o ApiType) MarshalCBOR() ([]byte, error) {
	return cbor.Marshal(strings.ToLower(o.String()))
}

// UnmarshalCBOR implements CBOR unmarshaling using the fxamacker/cbor library.
// It deserializes a CBOR representation back into an ApiType value. The parsing
// strategy mirrors UnmarshalJSON: it first tries to decode a string, then falls
// back to a uint8. This ensures compatibility with both string-encoded and
// numeric-encoded CBOR data.
//
// Parameters:
//   - p: The CBOR-encoded data to be unmarshaled
//
// Returns:
//   - error: Any error that occurred during unmarshaling
func (o *ApiType) UnmarshalCBOR(p []byte) error {
	var (
		s string
		i uint8
	)

	// Attempt to unmarshal as a string first. If the CBOR value is a text
	// string and it is non-empty, parse it using Parse().
	if e := cbor.Unmarshal(p, &s); e == nil && s != "" {
		*o = Parse(s)
		return nil
	}

	// If string unmarshaling failed, attempt to unmarshal as a uint8. This
	// handles the case where the CBOR value is an unsigned integer representing
	// the ApiType's underlying uint8 value.
	if e := cbor.Unmarshal(p, &i); e != nil {
		return e
	}

	*o = ParseUint8(i)
	return nil
}

// MarshalBinary implements the encoding.BinaryMarshaler interface. It provides
// binary serialization of ApiType values using CBOR encoding. This method serves
// as a wrapper around MarshalCBOR, making ApiType compatible with Go's standard
// binary marshaling interfaces. This is useful for use cases such as encoding
// ApiType in binary protocols, database storage, or network communication.
//
// Returns:
//   - []byte: The binary representation of the ApiType
//   - error: Any error that occurred during marshaling
func (o ApiType) MarshalBinary() ([]byte, error) {
	return o.MarshalCBOR()
}

// UnmarshalBinary implements the encoding.BinaryUnmarshaler interface. It provides
// binary deserialization of ApiType values using CBOR decoding. This method serves
// as a wrapper around UnmarshalCBOR, making ApiType compatible with Go's standard
// binary unmarshaling interfaces. This is useful for decoding ApiType from binary
// protocols, database storage, or network communication.
//
// Parameters:
//   - p: The binary data to be unmarshaled
//
// Returns:
//   - error: Any error that occurred during unmarshaling
func (o *ApiType) UnmarshalBinary(p []byte) error {
	return o.UnmarshalCBOR(p)
}

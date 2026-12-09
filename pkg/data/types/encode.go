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

package types

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/fxamacker/cbor/v2"
	audpkg "github.com/nabbar/auditor/pkg/generic"
)

// MarshalJSON implements the json.Marshaler interface.
//
// A code type is serialized as a JSON string containing the lower case
// textual representation, for example "function" or "constant", which keeps
// the serialized documents readable and stable across the versions of the
// auditor. If the code type is EntryNone, the method serializes the
// audpkg.Unknown marker as a JSON string instead.
//
// Returns:
//   - []byte: The JSON-encoded representation of the code type.
//   - error: Any error that occurred during the marshaling.
func (o CodeType) MarshalJSON() ([]byte, error) {
	if o == EntryNone {
		v := audpkg.Unknown
		return json.Marshal(v)
	}

	return json.Marshal(strings.ToLower(o.String()))
}

// UnmarshalJSON implements the json.Unmarshaler interface.
//
// The payload is first decoded as a JSON string and parsed with the Parse
// helper, which accepts the names in any case. If the payload is not a JSON
// string (or the string decoding fails), the payload is decoded as a JSON
// number and converted with the Get helper, so that both the textual and
// the numeric forms are accepted, except the number 0 (the zero value
// EntryNone must be passed as a string). If the resolved value is still
// EntryNone, the marshallEmpty helper is called to
// check for empty or unknown markers. If none of the approaches resolve the
// value, an error is returned.
//
// Parameters:
//   - p: The JSON-encoded data to be unmarshaled.
//
// Returns:
//   - error: Any error that occurred during the unmarshaling.
func (o *CodeType) UnmarshalJSON(p []byte) error {
	var (
		s string
		i uint8
		v CodeType
	)

	if e := json.Unmarshal(p, &s); e == nil {
		v = Parse(s)
	} else if e = json.Unmarshal(p, &i); e == nil {
		v = Get(i)
	}

	if v != EntryNone {
		*o = v
		return nil
	}

	if e := json.Unmarshal(p, &s); e == nil {
		return o.marshallEmpty(s)
	}

	return fmt.Errorf("invalid type: %s", string(p))
}

// MarshalCBOR implements CBOR marshaling using the fxamacker/cbor library.
//
// A code type is serialized as a CBOR string containing the lower case
// textual representation, which keeps the serialized documents readable and
// stable across the versions of the auditor. If the code type is EntryNone,
// the method serializes the audpkg.Unknown marker as a CBOR string instead.
//
// Returns:
//   - []byte: The CBOR-encoded representation of the code type.
//   - error: Any error that occurred during the marshaling.
func (o CodeType) MarshalCBOR() ([]byte, error) {
	if o == EntryNone {
		v := audpkg.Unknown
		return cbor.Marshal(v)
	}

	return cbor.Marshal(strings.ToLower(o.String()))
}

// UnmarshalCBOR implements CBOR unmarshaling using the fxamacker/cbor library.
//
// The payload is first decoded as a CBOR string and parsed with the Parse
// helper. If the payload is not a CBOR string (or the string decoding
// fails), the payload is decoded as a CBOR unsigned integer and
// converted with the Get helper, so that both the textual and the numeric
// forms are accepted, except the number 0 (the zero value
// EntryNone must be passed as a string). If the resolved value is still
// EntryNone, the marshallEmpty helper is called to check for empty or unknown
// markers. If none of the approaches resolve the value, an error is returned.
//
// Parameters:
//   - p: The CBOR-encoded data to be unmarshaled.
//
// Returns:
//   - error: Any error that occurred during the unmarshaling.
func (o *CodeType) UnmarshalCBOR(p []byte) error {
	var (
		s string
		i uint8
		v CodeType
	)

	if e := cbor.Unmarshal(p, &s); e == nil {
		v = Parse(s)
	} else if e = cbor.Unmarshal(p, &i); e == nil {
		v = Get(i)
	}

	if v != EntryNone {
		*o = v
		return nil
	}

	if e := cbor.Unmarshal(p, &s); e == nil {
		return o.marshallEmpty(s)
	}

	return fmt.Errorf("invalid type: %s", p)
}

// MarshalBinary implements the encoding.BinaryMarshaler interface.
//
// The CBOR encoding is used as the canonical binary representation of the
// code type, so the method simply delegates to MarshalCBOR.
//
// Returns:
//   - []byte: The binary representation of the code type.
//   - error: Any error that occurred during the marshaling.
func (o CodeType) MarshalBinary() ([]byte, error) {
	return o.MarshalCBOR()
}

// UnmarshalBinary implements the encoding.BinaryUnmarshaler interface.
//
// The method simply delegates to UnmarshalCBOR, which is the canonical binary
// decoding of the code type.
//
// Parameters:
//   - p: The binary data to be unmarshaled.
//
// Returns:
//   - error: Any error that occurred during the unmarshaling.
func (o *CodeType) UnmarshalBinary(p []byte) error {
	return o.UnmarshalCBOR(p)
}

// MarshalText implements the encoding.TextMarshaler interface.
//
// A code type is serialized as its lower case textual representation,
// consistent with the JSON and CBOR marshaling. For unknown code types
// (EntryNone), the method returns the empty string, signaling an
// unrepresentable value. This is because EntryNone.String() returns an
// empty string.
//
// Returns:
//   - []byte: The text-encoded representation of the code type.
//   - error: An error, which is always nil for this implementation.
//
// Note:
//   - Unlike MarshalJSON or MarshalCBOR, MarshalText does not emit the
//     audpkg.Unknown marker for unknown types. The empty string is used
//     instead, as required by the TextMarshaler contract.
func (o CodeType) MarshalText() ([]byte, error) {
	return []byte(strings.ToLower(o.String())), nil
}

// UnmarshalText implements the encoding.TextUnmarshaler interface.
//
// The text payload is parsed with the Parse helper, which accepts the
// names in any case. If the resolved value is EntryNone, the marshallEmpty
// helper is called to check for empty or unknown markers; if the value
// cannot be resolved, an error is returned.
//
// Parameters:
//   - p: The text data to be unmarshaled.
//
// Returns:
//   - error: Any error that occurred during the unmarshaling.
func (o *CodeType) UnmarshalText(p []byte) error {
	if c := Parse(string(p)); c != EntryNone {
		*o = c
		return nil
	}

	return o.marshallEmpty(string(p))
}

// marshallEmpty validates a raw string value and returns either an
// empty/unknown code type or an error if the value cannot be resolved.
//
// The function trims whitespace and strips surrounding double or single
// quotation marks from the input. It then checks whether the resulting
// string is empty or matches the audpkg.Unknown marker (case-insensitive).
// In either case, the receiver is set to EntryNone and nil is returned.
// If the string does not match either condition, an error describing the
// raw value is returned.
//
// Parameters:
//   - p: The raw string value to validate.
//
// Returns:
//   - error: nil if the value resolves to EntryNone, or an error
//     describing why the value could not be resolved.
func (o *CodeType) marshallEmpty(p string) error {
	s := strings.TrimSpace(p)
	s = strings.ReplaceAll(s, "\"", "")
	s = strings.ReplaceAll(s, "'", "")

	if s == "" || strings.EqualFold(s, audpkg.Unknown) {
		*o = EntryNone
		return nil
	}

	return fmt.Errorf("invalid type: %s", p)
}

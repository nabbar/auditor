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

package status

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/fxamacker/cbor/v2"
	audpkg "github.com/nabbar/auditor/pkg/generic"
)

// MarshalJSON implements the json.Marshaler interface.
//
// The status is serialized as the lowercased string representation of its
// status value, as returned by the String method. This textual form is
// preferred over a raw uint8 because it is human-readable and stable across
// Go versions, while still keeping the round trip exact. The string form is
// also consistent with the format emitted by the other serializers of the
// auditor.
//
// Returns:
//   - []byte: The JSON-encoded representation of the status as a quoted
//     string holding the lowercased status value.
//   - error: Always nil for a valid status, as no I/O or allocation failure
//     path exists for this operation.
func (o Status) MarshalJSON() ([]byte, error) {
	return json.Marshal(strings.ToLower(o.String()))
}

// UnmarshalJSON implements the json.Unmarshaler interface.
//
// The payload is decoded as a JSON string and parsed with Parse; if the
// payload is not a JSON string, it is decoded as a JSON number (uint8) and
// converted with Get. If the resolved value is still None, the payload is
// treated as an empty or unknown value: it is parsed through the marshallEmpty
// helper, which accepts blank strings and variants of "unknown".
//
// Parameters:
//   - p: The JSON-encoded byte slice to decode into the status.
//
// Returns:
//   - error: Any error that occurred during the unmarshaling. A type error is
//     returned when the payload cannot be parsed as a string or a number and
//     does not represent a known empty value.
func (o *Status) UnmarshalJSON(p []byte) error {
	var (
		r uint8
		s string
		v Status
	)

	if e := json.Unmarshal(p, &s); e == nil {
		v = Parse(s)
	} else if e = json.Unmarshal(p, &r); e == nil {
		v = Get(r)
	}

	if v != None {
		*o = v
		return nil
	}

	if e := json.Unmarshal(p, &s); e == nil {
		return o.marshallEmpty(s)
	}

	return fmt.Errorf("invalid type: %s", string(p))
}

// MarshalCBOR serializes the status as the lowercased string representation
// produced by the String method, using the cbor/v2 library. The textual form
// is used instead of a raw uint8 to produce a CBOR string that is consistent
// with the format emitted by the other serializers.
//
// The CBOR string format is the canonical binary representation of the status:
// it is the one used by MarshalBinary and by UnmarshalBinary, so that the
// binary and text round trips share the same canonical encoding.
//
// Returns:
//   - []byte: The CBOR-encoded representation of the status.
//   - error: Any error that occurred during the marshaling.
func (o Status) MarshalCBOR() ([]byte, error) {
	return cbor.Marshal(strings.ToLower(o.String()))
}

// UnmarshalCBOR deserializes a Status from a CBOR-encoded byte slice that
// holds a string or a uint8 value.
//
// The payload is decoded as a CBOR string and parsed with Parse; if the
// payload is not a CBOR string, it is decoded as a CBOR unsigned integer and
// converted with Get. If the resolved value is still None, the payload is
// treated as an empty or unknown value through the marshallEmpty
// helper, which accepts blank strings and variants of "unknown".
//
// Parameters:
//   - p: The CBOR-encoded byte slice to decode into the status.
//
// Returns:
//   - error: Any error that occurred during the unmarshaling. A type error is
//     returned when the payload cannot be decoded as a string or an unsigned
//     integer and does not represent a known empty value.
func (o *Status) UnmarshalCBOR(p []byte) error {
	var (
		s string
		r uint8
		v Status
	)

	if e := cbor.Unmarshal(p, &s); e == nil {
		v = Parse(s)
	} else if e = cbor.Unmarshal(p, &r); e == nil {
		v = Get(r)
	}

	if v != None {
		*o = v
		return nil
	}

	if e := cbor.Unmarshal(p, &s); e == nil {
		return o.marshallEmpty(s)
	}

	return fmt.Errorf("invalid type: %s", string(p))
}

// MarshalBinary implements the encoding.BinaryMarshaler interface.
//
// The CBOR format is used as the canonical binary representation of the
// status, so the method simply delegates to MarshalCBOR.
//
// Returns:
//   - []byte: The binary representation of the status.
//   - error: Any error that occurred during the marshaling.
func (o Status) MarshalBinary() ([]byte, error) {
	return o.MarshalCBOR()
}

// UnmarshalBinary implements the encoding.BinaryUnmarshaler interface.
//
// The method delegates to UnmarshalCBOR, which accepts both CBOR strings and
// CBOR unsigned integers as valid input formats.
//
// Parameters:
//   - p: The binary byte slice to decode into the status.
//
// Returns:
//   - error: Any error that occurred during the unmarshaling.
func (o *Status) UnmarshalBinary(p []byte) error {
	return o.UnmarshalCBOR(p)
}

// MarshalText implements the encoding.TextMarshaler interface.
//
// The status is serialized as the lowercased string representation produced
// by the String method. This textual form is consistent with the format used
// by MarshalJSON and MarshalCBOR, and it is the canonical representation
// used by text-based contexts such as environment variables, flags, or map
// keys.
//
// Returns:
//   - []byte: The text representation of the status as a lowercased string.
//   - error: Always nil, as no I/O or allocation failure path exists for this
//     operation.
//
// See Also:
//   - UnmarshalText: the inverse operation.
//   - MarshalJSON: uses the same textual representation internally.
func (o Status) MarshalText() ([]byte, error) {
	return []byte(strings.ToLower(o.String())), nil
}

// UnmarshalText implements the encoding.TextUnmarshaler interface.
//
// The text is parsed through the Parse function. If a valid Status is found
// the receiver is set and nil is returned; otherwise the input is treated as
// an empty or unknown value through the marshallEmpty helper, which accepts
// blank strings and variants of "unknown".
//
// Parameters:
//   - p: The text byte slice to decode into the status.
//
// Returns:
//   - error: Any error that occurred during the unmarshaling. A type error is
//     returned when the text cannot be parsed as a valid status and does not
//     represent a known empty value.
//
// See Also:
//   - MarshalText: the inverse operation.
//   - UnmarshalJSON: uses the same Parse-based decoding path.
func (o *Status) UnmarshalText(p []byte) error {
	if c := Parse(string(p)); c != None {
		*o = c
		return nil
	}

	return o.marshallEmpty(string(p))
}

// marshallEmpty handles the case where the decoded value is an empty or
// unknown status. It strips whitespace and common quote characters (double and
// single quotes) from the input, then checks whether the result is blank or
// equivalent to the audpkg.Unknown sentinel. If so, the receiver is set to
// None and nil is returned. Otherwise the input string is reported as an
// invalid type.
func (o *Status) marshallEmpty(p string) error {
	s := strings.TrimSpace(p)
	s = strings.ReplaceAll(s, "\"", "")
	s = strings.ReplaceAll(s, "'", "")

	if s == "" || strings.EqualFold(s, audpkg.Unknown) {
		*o = None
		return nil
	}

	return fmt.Errorf("invalid type: %s", p)
}

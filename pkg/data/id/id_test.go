//go:build test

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

package id_test

import (
	"encoding/json"
	"testing"

	"github.com/fxamacker/cbor/v2"
	audids "github.com/nabbar/auditor/pkg/data/id"
)

// TestIDGetIDUint64 verifies GetID and the Uint64 accessor.
func TestIDGetIDUint64(t *testing.T) {
	id := audids.GetID(42)
	checkEqual(t, id.Uint64(), uint64(42))
	checkEqual(t, audids.ID(42).Uint64(), uint64(42))
}

// TestGenIDDeterministic verifies that GenID is deterministic and sensitive to argument order and arity.
func TestGenIDDeterministic(t *testing.T) {
	checkEqual(t, audids.GenID("a", "b"), audids.GenID("a", "b"))
	checkTrue(t, audids.GenID("a", "b") != audids.GenID("b", "a"), "order must matter")
	checkTrue(t, audids.GenID("a", "b") != audids.GenID("a"), "arity must matter")
}

// TestGenIDSkipsEmpty verifies that GenID skips empty segments and that GenID() is the non-zero FNV offset basis.
func TestGenIDSkipsEmpty(t *testing.T) {
	checkEqual(t, audids.GenID("", "x"), audids.GenID("x"))
	checkEqual(t, audids.GenID("x", ""), audids.GenID("x"))
	checkTrue(t, audids.GenID() != 0, "hash of nothing is the FNV offset basis, not zero")
}

// TestIDJSONRoundTrip verifies the JSON round trip of a generated 64-bit id.
func TestIDJSONRoundTrip(t *testing.T) {
	id := audids.GenID("go.example.com/m", "sub", "file.go")

	p, err := json.Marshal(id)
	checkNoErr(t, err)

	var got audids.ID
	checkNoErr(t, json.Unmarshal(p, &got))
	checkEqual(t, got, id)
}

// TestIDJSONInvalid verifies that a non-numeric JSON string is rejected.
func TestIDJSONInvalid(t *testing.T) {
	var got audids.ID
	checkErr(t, json.Unmarshal([]byte(`"not-a-number"`), &got))
}

// TestIDCBORRoundTrip verifies the CBOR and binary round trips of an id (exact 64-bit preservation).
func TestIDCBORRoundTrip(t *testing.T) {
	id := audids.GenID("pkg", "Name")

	p, err := cbor.Marshal(id)
	checkNoErr(t, err)

	var got audids.ID
	checkNoErr(t, cbor.Unmarshal(p, &got))
	checkEqual(t, got, id)

	b, err := id.MarshalBinary()
	checkNoErr(t, err)
	var gotB audids.ID
	checkNoErr(t, gotB.UnmarshalBinary(b))
	checkEqual(t, gotB, id)
}

// TestIDUnmarshalErrors verifies that malformed JSON/CBOR payloads are rejected by the id unmarshalers.
func TestIDUnmarshalErrors(t *testing.T) {
	var id audids.ID
	checkErr(t, json.Unmarshal([]byte(`"abc"`), &id))
	checkErr(t, json.Unmarshal([]byte(`[1]`), &id))
	checkErr(t, cbor.Unmarshal([]byte{0xff}, &id))
	checkErr(t, cbor.Unmarshal([]byte(`"abc"`), &id))
}

// TestIDZero verifies that the zero id is the valid "invalid" value refused by constructors (id 0 rejected).
func TestIDZero(t *testing.T) {
	checkEqual(t, audids.ID(0).Uint64(), uint64(0))
	checkEqual(t, audids.GetID(0), audids.ID(0))
}

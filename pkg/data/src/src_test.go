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

package src_test

import (
	"bytes"
	"encoding/json"
	"sync"
	"testing"

	"github.com/fxamacker/cbor/v2"
	audsrc "github.com/nabbar/auditor/pkg/data/src"
)

// TestSourceNewGet verifies New and the Get round trip of the raw content.
func TestSourceNewGet(t *testing.T) {
	data := []byte("package main\n\nfunc main() {}\n")
	s := audsrc.New(data)

	checkTrue(t, !s.IsEmpty(), "New with data must not be empty")

	got, err := s.Get()
	checkNoErr(t, err)
	checkTrue(t, bytes.Equal(got, data), "Get must return the original bytes")
}

// TestSourceEmpty verifies IsEmpty for Empty and for nil/empty content.
func TestSourceEmpty(t *testing.T) {
	checkTrue(t, audsrc.Empty().IsEmpty(), "Empty() must be empty")
	checkTrue(t, audsrc.New(nil).IsEmpty(), "New(nil) must be empty")
	checkTrue(t, audsrc.New([]byte{}).IsEmpty(), "New([]byte{}) must be empty")
}

// TestSourceIsEqual verifies IsEqual semantics, including that two empty sources are not equal.
func TestSourceIsEqual(t *testing.T) {
	a := audsrc.New([]byte("hello"))
	b := audsrc.New([]byte("hello"))
	c := audsrc.New([]byte("world"))

	checkTrue(t, a.IsEqual(b), "same content must be equal")
	checkTrue(t, !a.IsEqual(c), "different content must differ")
	checkTrue(t, !a.IsEqual(audsrc.Empty()), "empty must never equal non-empty")
	checkTrue(t, !audsrc.Empty().IsEqual(audsrc.Empty()), "two empties must not be equal")
}

// TestSourceMerge verifies Merge: wrong type rejected, content replaced on success.
func TestSourceMerge(t *testing.T) {
	a := audsrc.New([]byte("aaa"))
	b := audsrc.New([]byte("bbb"))

	checkTrue(t, !a.Merge("not a source"), "Merge with wrong type must return false")
	checkTrue(t, a.Merge(b), "Merge with a source must return true")

	got, err := a.Get()
	checkNoErr(t, err)
	checkTrue(t, bytes.Equal(got, []byte("bbb")), "Merge must replace the content")
}

// TestSourceJSONRoundTrip verifies the JSON round trip of binary content.
func TestSourceJSONRoundTrip(t *testing.T) {
	s := audsrc.New([]byte{0x00, 0xFF, 'a', 'b'})

	p, err := json.Marshal(s)
	checkNoErr(t, err)

	got := audsrc.Empty()
	checkNoErr(t, json.Unmarshal(p, &got))
	checkTrue(t, s.IsEqual(got), "JSON round trip must preserve the content")
}

// TestSourceCBORRoundTrip verifies the CBOR and binary round trips of the source content.
func TestSourceCBORRoundTrip(t *testing.T) {
	s := audsrc.New([]byte("binary \x00 content"))

	p, err := cbor.Marshal(s)
	checkNoErr(t, err)

	got := audsrc.Empty()
	checkNoErr(t, cbor.Unmarshal(p, &got))
	checkTrue(t, s.IsEqual(got), "CBOR round trip must preserve the content")

	b, err := s.MarshalBinary()
	checkNoErr(t, err)
	gotB := audsrc.Empty()
	checkNoErr(t, gotB.UnmarshalBinary(b))
	checkTrue(t, s.IsEqual(gotB), "binary round trip must preserve the content")
}

// TestSourceUnmarshalErrors verifies that malformed JSON/CBOR payloads are rejected by the source unmarshalers.
func TestSourceUnmarshalErrors(t *testing.T) {
	s := audsrc.Empty()
	checkErr(t, json.Unmarshal([]byte(`123`), s))
	checkErr(t, json.Unmarshal([]byte(`[1]`), s))
	checkErr(t, cbor.Unmarshal([]byte{0xff}, s))
}

// TestSourceIsEqualSymmetric verifies that IsEqual is symmetric.
func TestSourceIsEqualSymmetric(t *testing.T) {
	a := audsrc.New([]byte("x"))
	b := audsrc.New([]byte("x"))
	checkTrue(t, a.IsEqual(b) && b.IsEqual(a), "IsEqual must be symmetric")
}

// TestSourceMergeConcurrent is a regression test for the Merge/source race
// (audit D76): Merge reads the source's content, so a Merge running
// concurrently with writes on the merged source must stay data-race free.
// Run with `go test -race` to actually detect the race; a plain run only
// checks that the concurrent merges complete without deadlock or panic.
func TestSourceMergeConcurrent(t *testing.T) {
	src := audsrc.New([]byte("source"))
	other := audsrc.New([]byte("other"))
	dst := audsrc.New([]byte("dst"))

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				_ = dst.Merge(src) // reads src's content
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				_ = src.Merge(other) // writes src's content
			}
		}()
	}
	wg.Wait()

	got, err := dst.Get()
	checkNoErr(t, err)
	checkTrue(t, len(got) > 0, "merged destination must hold content")
}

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
	"encoding/hex"
	"slices"
	"sync"
)

// mdl is the internal implementation of the Source interface.
//
// It stores source content as a hexadecimal-encoded string. The hex encoding allows
// binary data to be safely transmitted and stored as printable ASCII characters,
// preserving data integrity. All methods that read or write the d field acquire
// the appropriate lock (RLock for reads, Lock for writes) through the m mutex.
type mdl struct {
	// m guards concurrent access to the d field. Read operations use RLock/RUnlock
	// and write operations use Lock/Unlock.
	m sync.RWMutex

	// d is the hexadecimal-encoded representation of the source content.
	//
	// The raw byte data is encoded into a hex string to provide safe storage and
	// transmission of binary content. Hex encoding ensures that all bytes can be
	// represented as printable ASCII characters, preserving the original data
	// integrity.
	d string
}

// IsEmpty checks whether the source content is empty or invalid.
//
// It calls Get, which acquires a read lock on o.m via RLock and decodes the
// hex-encoded string o.d using hex.DecodeString. It returns true if either:
//  1. The decoding fails (indicating corrupted or invalid hex data).
//  2. The decoded content is empty (zero-length byte slice).
//
// Returns:
//   - true if the content is empty, decoding fails, or contains no valid data.
//   - false otherwise.
func (o *mdl) IsEmpty() bool {
	s, e := o.Get()
	return e != nil || len(s) < 1
}

// IsEqual compares this source with another source for equality.
//
// The comparison follows these steps:
//  1. If either source is empty (as determined by IsEmpty), returns false.
//  2. Decodes the content of both sources using Get(), which acquires a read
//     lock on o.m via RLock and decodes the hex-encoded string using
//     hex.DecodeString.
//  3. If decoding fails for either source, returns false.
//  4. Compares the two byte slices with slices.Compare; returns true if they
//     are identical, false otherwise.
//
// Parameters:
//   - f: another Source instance to compare against.
//
// Returns:
//   - true if both models contain identical decoded content.
//   - false if either source is empty, decoding fails, or the content differs.
func (o *mdl) IsEqual(f Source) bool {
	if o.IsEmpty() || f.IsEmpty() {
		return false
	}

	if d, e := f.Get(); e != nil {
		return false
	} else if t, e := o.Get(); e != nil {
		return false
	} else {
		return slices.Compare(d, t) == 0
	}
}

// Merge merges the content from another source into this source.
//
// It acquires a write lock on o.m via Lock and defers Unlock. It then
// performs a type assertion on the argument to *mdl. If the assertion succeeds
// and the argument is not nil, the hex-encoded content of the argument is read
// under the source's own read lock (s.m.RLock) and copied to o.d only if it
// differs from the current value; otherwise the copy is skipped. If the
// argument is the receiver itself, the merge is a no-op returning true (the
// write lock is already held, taking the source read lock would self-deadlock).
// If the assertion fails or the argument is nil, the method returns
// false without modifying o.d.
//
// Parameters:
//   - a: the source to merge from. It must be of type *mdl, otherwise the
//     merge fails.
//
// Returns:
//   - true if the merge operation succeeded, which means that the argument
//     has been a valid *mdl.
//   - false if the merge failed, which means that the argument was not of type
//     *mdl or was nil.
func (o *mdl) Merge(a any) bool {
	var (
		k bool
		s *mdl
	)

	o.m.Lock()
	defer o.m.Unlock()

	if s, k = a.(*mdl); !k || s == nil {
		return false
	}

	if s == o {
		return true
	}

	s.m.RLock()
	d := s.d
	s.m.RUnlock()

	if d != o.d {
		o.d = d
	}

	return true
}

// Get retrieves the decoded source content as a byte slice.
//
// It acquires a read lock on o.m via RLock and defers RUnlock to ensure safe
// concurrent access. It then decodes the hex-encoded string o.d using
// hex.DecodeString and returns the resulting byte slice. If the hex string
// contains invalid characters, hex.DecodeString returns a non-nil error.
//
// Returns:
//   - []byte: the decoded source content (may be empty if the original was empty).
//   - error: any error that occurred during decoding (nil if successful).
func (o *mdl) Get() ([]byte, error) {
	o.m.RLock()
	defer o.m.RUnlock()

	return hex.DecodeString(o.d)
}

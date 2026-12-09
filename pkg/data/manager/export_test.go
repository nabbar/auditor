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

package manager

import (
	"testing"

	audcol "github.com/nabbar/auditor/pkg/data/collection"
	audent "github.com/nabbar/auditor/pkg/data/entry"
	audmod "github.com/nabbar/auditor/pkg/data/mod"
	audpkg "github.com/nabbar/auditor/pkg/data/pkg"
)

// export_test.go (white-box): exposes the private helpers so their defensive
// branches can be covered from the test binary.

// ExportUnmarshalJSON forwards a JSON payload to the concrete manager behind
// the Manager interface (the interface itself cannot be unmarshaled into).
func ExportUnmarshalJSON(m Manager, p []byte) error {
	if v, ok := m.(*mdl); ok {
		return v.UnmarshalJSON(p)
	}
	return nil
}

// ExportUnmarshallApply exposes the private (*mdl).unmarshallApply.
func ExportUnmarshallApply(o *mdl, r *Export) error {
	return o.unmarshallApply(r)
}

// ExportMarshallObj exposes the private (*mdl).marshallObj.
func ExportMarshallObj(o *mdl) *Export {
	return o.marshallObj()
}

// ExportUnmarshallObj exposes the private (*mdl).unmarshallObj.
func ExportUnmarshallObj(o *mdl) *Export {
	return o.unmarshallObj()
}

// fakeCollection wraps a real collection but is not the internal *mdl[M]:
// Collection.SetCollection must reject it.
type fakeCollection[M any] struct {
	audcol.Collection[M]
}

// TestExportMarshallHelpers verifies that the white-box marshallObj/unmarshallObj helpers return fully populated Export structs with fresh collections.
func TestExportMarshallHelpers(t *testing.T) {
	o := newBareManager()
	if e := ExportMarshallObj(o); e == nil || e.Mod == nil || e.Pkg == nil || e.Ent == nil {
		t.Fatalf("marshallObj must return a fully populated Export: %#v", e)
	}
	if e := ExportUnmarshallObj(o); e == nil || e.Mod == nil || e.Pkg == nil || e.Ent == nil {
		t.Fatalf("unmarshallObj must return fresh collections: %#v", e)
	}
}

// TestExportUnmarshallApplyNil verifies that the manager unmarshallApply(nil) returns an error (B13 guard).
func TestExportUnmarshallApplyNil(t *testing.T) {
	o := newBareManager()
	if err := ExportUnmarshallApply(o, nil); err == nil {
		t.Fatal("unmarshallApply(nil) must return an error")
	}
}

// TestExportUnmarshallApplyForeignCollections verifies that unmarshallApply rejects Export structs holding collections of a foreign (non-mdl) type.
func TestExportUnmarshallApplyForeignCollections(t *testing.T) {
	o := newBareManager()

	r := ExportUnmarshallObj(o)
	r.Mod = fakeCollection[audmod.Module]{audcol.New[audmod.Module](audmod.Empty)}
	if err := ExportUnmarshallApply(o, r); err == nil {
		t.Fatal("a foreign module collection must be rejected")
	}

	r = ExportUnmarshallObj(o)
	r.Pkg = fakeCollection[audpkg.Package]{audcol.New[audpkg.Package](audpkg.Empty)}
	if err := ExportUnmarshallApply(o, r); err == nil {
		t.Fatal("a foreign package collection must be rejected")
	}

	r = ExportUnmarshallObj(o)
	r.Ent = fakeCollection[audent.Entry]{audcol.New[audent.Entry](audent.Empty)}
	if err := ExportUnmarshallApply(o, r); err == nil {
		t.Fatal("a foreign entry collection must be rejected")
	}
}

// TestExportUnmarshallApplyValid verifies that unmarshallApply accepts a well-formed Export and reloads the three collections.
func TestExportUnmarshallApplyValid(t *testing.T) {
	o := newBareManager()
	r := ExportUnmarshallObj(o)
	if err := ExportUnmarshallApply(o, r); err != nil {
		t.Fatal(err)
	}
}

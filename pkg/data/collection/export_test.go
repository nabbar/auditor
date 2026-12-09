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

package collection

import (
	"encoding/json"
	"testing"

	audids "github.com/nabbar/auditor/pkg/data/id"
	audmod "github.com/nabbar/auditor/pkg/data/mod"
)

// export_test.go (white-box): exposes the private unmarshallApply helper so
// its error branches can be covered from the test binary.

// ExportUnmarshallApply exposes the private (*mdl[M]).unmarshallApply.
func ExportUnmarshallApply[M any](o *mdl[M], r map[audids.ID]any, mode int) error {
	return o.unmarshallApply(r, mode)
}

// TestExportUnmarshallApplyJSONMarshalError verifies that unmarshallApply in JSON mode fails cleanly when a model value cannot be marshaled to JSON.
func TestExportUnmarshallApplyJSONMarshalError(t *testing.T) {
	c := New[any](func() any { return nil }).(*mdl[any])
	// a channel value cannot be marshaled to JSON
	err := ExportUnmarshallApply(c, map[audids.ID]any{audids.ID(1): make(chan int)}, modeJSON)
	if err == nil {
		t.Fatal("expected a JSON marshal error")
	}
}

// TestExportUnmarshallApplyCBORError verifies that unmarshallApply in CBOR mode fails cleanly when a model value cannot be marshaled to CBOR.
func TestExportUnmarshallApplyCBORError(t *testing.T) {
	c := New[any](func() any { return nil }).(*mdl[any])
	// modeCBOR (default branch) with a value cbor cannot marshal
	err := ExportUnmarshallApply(c, map[audids.ID]any{audids.ID(1): make(chan int)}, modeCBOR)
	if err == nil {
		t.Fatal("expected a CBOR marshal error")
	}
}

// TestExportUnmarshallApplyNonUnmarshaler verifies that unmarshallApply rejects model values that do not implement the unmarshaler contract.
func TestExportUnmarshallApplyNonUnmarshaler(t *testing.T) {
	c := New[any](func() any { return 0 }).(*mdl[any])
	// the constructor product does not implement json.Unmarshaler
	err := ExportUnmarshallApply(c, map[audids.ID]any{audids.ID(1): "x"}, modeJSON)
	if err == nil {
		t.Fatal("expected an invalid type error")
	}
}

// TestExportUnmarshallApplySuccess verifies that unmarshallApply in JSON mode decodes a payload into the model and stores it under its id.
func TestExportUnmarshallApplySuccess(t *testing.T) {
	// the constructor product must implement json.Unmarshaler: use a module
	m0 := audmod.New("go.example.com/x", "go.mod")
	if m0 == nil {
		t.Fatal("nil module")
	}
	m0.SetStatusParsed() // a None status does not round-trip through JSON
	b, err := json.Marshal(m0)
	if err != nil {
		t.Fatal(err)
	}
	var val any
	if err := json.Unmarshal(b, &val); err != nil {
		t.Fatal(err)
	}

	c := New[audmod.Module](audmod.Empty).(*mdl[audmod.Module])
	id := audids.ID(7)
	if err := ExportUnmarshallApply(c, map[audids.ID]any{id: val}, modeJSON); err != nil {
		t.Fatal(err)
	}
	if got := c.l[id]; got == nil || got.GetMod() != "go.example.com/x" {
		t.Fatalf("unexpected stored value: %#v", got)
	}
}

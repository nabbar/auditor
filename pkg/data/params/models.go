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

package params

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	audtps "github.com/nabbar/auditor/pkg/data/types"
	audtls "github.com/nabbar/auditor/pkg/tools"
)

// mdl represents a parameter configuration model.
//
// This struct implements the Params interface and serves as the concrete
// implementation for the parameter configuration management. It holds:
//   - mx: A sync.RWMutex protecting concurrent access to the internal state.
//   - nm: The name of the parameter configuration.
//   - pk: The external package name of the parameter configuration.
//   - tc: The code type (audtps.CodeType) that categorizes the parameter
//     configuration.
//   - ts: The specific type string that provides an additional context for
//     the code type.
//   - sm: The summary or the description that explains what the configuration
//     represents.
//   - inp: The map of input parameter configurations, keyed by index.
//   - out: The map of output parameter configurations, keyed by index.
//
// The mdl struct is designed to be used internally by the package and is not
// exposed directly to the external consumers of the API.
type mdl struct {
	mx sync.RWMutex

	// nm represents the name of the parameter configuration, when it is set.
	//
	// The name is optional: a parameter may be described by its type only.
	nm string

	// pk represents the package of the parameter configuration, when it is set.
	//
	// The package is optional: a parameter may be described by its type only.
	pk string

	// tc represents the code type associated with this parameter
	// configuration.
	//
	// This field stores the categorization of the parameter configuration
	// using the audtps.CodeType enum values. It determines what kind of
	// parameter configuration this instance represents.
	tc audtps.CodeType

	// ts represents the specific type string for the code type.
	//
	// This field provides an additional contextual information about the code
	// type. For some code types, a type string is required to fully specify
	// the configuration.
	ts string

	// sm represents the summary or the description of this parameter
	// configuration.
	//
	// This field contains a human readable description that explains what this
	// parameter configuration represents and what its purpose is within the
	// system.
	sm string

	// inp represents the map of the input parameter configurations.
	//
	// This field stores the parameter configurations that serve as inputs to
	// this parameter configuration. These are typically the upstream
	// dependencies or the sources of data that feed into this configuration.
	inp map[int]Params

	// out represents the map of the output parameter configurations.
	//
	// This field stores the parameter configurations that serve as outputs from
	// this parameter configuration. These are typically the downstream
	// consumers or the destinations of the data produced by this
	// configuration.
	out map[int]Params
}

// IsEmpty checks if the parameter configuration is empty.
//
// Returns true if the code type is EntryNone or if the type string
// representation is empty (length < 1), indicating that no meaningful
// configuration has been set.
//
// Returns:
//   - bool: true when the configuration carries no usable type information.
func (o *mdl) IsEmpty() bool {
	o.mx.RLock()

	if o.tc == audtps.EntryNone {
		o.mx.RUnlock()
		return true
	}

	o.mx.RUnlock()

	return len(o.GetTypeString()) < 1
}

// IsEqual compares this parameter configuration with another one for
// structural equality.
//
// Two configurations are equal when neither is empty and all of the following
// match: the type code, the type string (compared via the String() representation
// which delegates to GetTypeString), the summary, the name, the package, and the
// input and output maps. For the maps, both the keys and the values are compared
// recursively by calling IsEqual on each nested element. The map comparison
// uses audtls.GetSliceStringer to convert the maps to string-keyed maps for
// structural comparison via maps.Equal, then performs a second pass that compares
// each nested Params value recursively.
//
// Parameters:
//   - f: The Params instance to compare against.
//
// Returns:
//   - bool: true if all fields are structurally identical, false otherwise.
func (o *mdl) IsEqual(f Params) bool {
	if o.IsEmpty() || f.IsEmpty() {
		return false
	}

	if vc, _ := f.GetType(); vc == audtps.EntryNone || o.tc == audtps.EntryNone {
		return false
	}

	if o.String() != f.String() {
		return false
	}

	if o.GetSummary() != f.GetSummary() {
		return false
	}

	if o.GetName() != f.GetName() {
		return false
	}

	if o.GetPackage() != f.GetPackage() {
		return false
	}

	if !maps.Equal(audtls.GetSliceStringer(o.GetInput()), audtls.GetSliceStringer(f.GetInput())) {
		return false
	}

	if !maps.Equal(audtls.GetSliceStringer(o.GetOutput()), audtls.GetSliceStringer(f.GetOutput())) {
		return false
	}

	l := f.GetInput()
	for k, v := range o.GetInput() {
		j, ok := l[k]

		if !ok {
			return false
		}

		if v == nil && j == nil {
			continue
		}

		if v == nil || j == nil {
			return false
		}

		if !v.IsEqual(j) {
			return false
		}
	}

	l = f.GetOutput()
	for k, v := range o.GetOutput() {
		j, ok := l[k]

		if !ok {
			return false
		}

		if v == nil && j == nil {
			continue
		}

		if v == nil || j == nil {
			return false
		}

		if !v.IsEqual(j) {
			return false
		}
	}

	return true
}

// Clone creates and returns a deep copy of this parameter configuration.
//
// The returned copy has its own independent internal state, including
// cloned input and output parameter maps. Each nested parameter in the
// input and output maps is also cloned recursively. Nil and empty
// placeholder entries are skipped and do not appear in the clone.
// Modifying the clone will not affect the original configuration. The
// mutex in the clone is a fresh sync.RWMutex and is independent of the
// original.
//
// Returns:
//   - Params: A deep copy of this parameter configuration.
func (o *mdl) Clone() Params {
	o.mx.RLock()
	defer o.mx.RUnlock()

	var n = &mdl{
		mx:  sync.RWMutex{},
		nm:  o.nm,
		pk:  o.pk,
		tc:  o.tc,
		ts:  o.ts,
		sm:  o.sm,
		inp: make(map[int]Params),
		out: make(map[int]Params),
	}

	for _, k := range slices.Sorted(maps.Keys(o.inp)) {
		if o.inp[k] != nil && !o.inp[k].IsEmpty() {
			n.inp[k] = o.inp[k].Clone()
		}
	}

	if len(n.inp) < 1 {
		n.inp = nil
	}

	for _, k := range slices.Sorted(maps.Keys(o.out)) {
		if o.out[k] != nil && !o.out[k].IsEmpty() {
			n.out[k] = o.out[k].Clone()
		}
	}

	if len(n.out) < 1 {
		n.out = nil
	}

	return n
}

// SetName sets the name of this parameter configuration.
//
// Parameters:
//   - s: The name string to assign to this parameter configuration.
func (o *mdl) SetName(s string) {
	o.mx.Lock()
	defer o.mx.Unlock()

	o.nm = s
}

// GetName retrieves the name of this parameter configuration.
//
// Returns:
//   - string: The current name of the parameter configuration.
func (o *mdl) GetName() string {
	o.mx.RLock()
	defer o.mx.RUnlock()

	return o.nm
}

// SetPackage sets the external package name of this parameter configuration.
//
// Parameters:
//   - s: The package name string to assign to this parameter configuration.
func (o *mdl) SetPackage(s string) {
	o.mx.Lock()
	defer o.mx.Unlock()

	o.pk = s
}

// GetPackage retrieves the external package name of this parameter configuration.
//
// Returns:
//   - string: The current package name of the parameter configuration.
func (o *mdl) GetPackage() string {
	o.mx.RLock()
	defer o.mx.RUnlock()

	return o.pk
}

// SetSummary updates the summary description of this parameter
// configuration.
//
// This method allows the modification of the descriptive information
// associated with the parameter configuration. The summary provides a context
// about what the configuration represents and about its purpose within the
// system.
//
// Parameters:
//   - p: The summary description string to assign.
func (o *mdl) SetSummary(p string) {
	o.mx.Lock()
	defer o.mx.Unlock()

	o.sm = p
}

// GetSummary retrieves the summary description of this parameter
// configuration.
//
// Returns the current summary string that describes the parameter
// configuration. This method allows an access to the descriptive information
// associated with the configuration.
//
// Returns:
//   - string: The current summary description of the parameter configuration.
func (o *mdl) GetSummary() string {
	o.mx.RLock()
	defer o.mx.RUnlock()

	return o.sm
}

// GetType retrieves the code type and its associated type string.
//
// Returns the code type (audtps.CodeType) and the type string (string) values.
// The code type represents the category or the classification of the
// parameter configuration, while the type string provides an additional
// contextual information about the type.
//
// Returns:
//   - audtps.CodeType: The code type representing the category or the
//     classification.
//   - string: The type string providing additional contextual information.
func (o *mdl) GetType() (audtps.CodeType, string) {
	o.mx.RLock()
	defer o.mx.RUnlock()

	return o.tc, o.ts
}

// GetTypeString generates a formatted string representation of the code
// type and of its associated type string.
//
// If the type string is non-empty and not equal (case-insensitive) to the
// code type's String() representation, the result is formatted as
// "CodeType: TypeString". Otherwise it is just the CodeType.String()
// representation. This method provides a standardized way to represent the
// parameter configurations in a readable format, making it suitable for the
// logging, the debugging and the user interfaces.
//
// Returns:
//   - string: The formatted string representation of the code type and of the
//     type string.
func (o *mdl) GetTypeString() string {
	if c, s := o.GetType(); len(s) > 0 && !strings.EqualFold(s, c.String()) {
		return fmt.Sprintf("%s: %s", c.String(), s)
	} else {
		return c.String()
	}
}

// GetTypeCode retrieves the code type of this parameter configuration.
//
// Returns:
//   - audtps.CodeType: The code type categorizing this parameter configuration.
func (o *mdl) GetTypeCode() audtps.CodeType {
	c, _ := o.GetType()
	return c
}

// String returns a string representation of this parameter configuration.
//
// It uses the formatted type string as the primary representation. This method
// satisfies the fmt.Stringer interface and provides a convenient way to
// convert the parameter configurations to their string form for the display
// or the logging purposes.
//
// Returns:
//   - string: The string representation of the parameter configuration.
func (o *mdl) String() string {
	return o.GetTypeString()
}

// GetInput retrieves the map of the input parameter configurations.
//
// Returns a deep copy of the input parameter configurations map. Both the
// map itself and each nested Params value are cloned, so the caller may
// safely modify the returned map and its entries without affecting the
// internal state of this configuration. Nil and empty placeholder entries are
// skipped and do not appear in the returned map.
//
// Returns:
//   - map[int]Params: A deep copy of the map containing the input
//     parameter configurations.
func (o *mdl) GetInput() map[int]Params {
	o.mx.RLock()
	defer o.mx.RUnlock()

	n := make(map[int]Params)

	for _, k := range slices.Sorted(maps.Keys(o.inp)) {
		if o.inp[k] != nil && !o.inp[k].IsEmpty() {
			n[k] = o.inp[k].Clone()
		}
	}

	return n
}

// SetInput sets the map of the input parameter configurations.
//
// This method replaces the current input map with a copy of the provided
// map. The nil parameters in the provided map are copied as-is.
//
// Parameters:
//   - p: A map of Params instances to set as the input parameters.
func (o *mdl) SetInput(p map[int]Params) {
	o.mx.Lock()
	defer o.mx.Unlock()

	o.inp = make(map[int]Params, len(p))
	maps.Copy(o.inp, p)
}

// UpdInput updates the input parameter configuration at index i.
//
// If the input map is empty, it is initialized. If an entry already exists at
// index i, its value is replaced with the provided parameter configuration.
// If no entry exists at index i, the map is not modified.
//
// Parameters:
//   - i: The index of the input parameter to update.
//   - p: The Params instance to set at index i.
func (o *mdl) UpdInput(i int, p Params) {
	o.mx.Lock()
	defer o.mx.Unlock()

	if len(o.inp) < 1 {
		o.inp = make(map[int]Params)
	}

	if _, k := o.inp[i]; k {
		o.inp[i] = p
	}
}

// DelInput removes all the input parameter configurations.
//
// This method clears all the input parameter configurations by setting the
// map to nil. After calling this method, the input map is empty and the
// configuration does not hold any reference to the removed parameters
// anymore.
func (o *mdl) DelInput() {
	o.mx.Lock()
	defer o.mx.Unlock()

	o.inp = nil
}

// GetOutput retrieves the map of the output parameter configurations.
//
// Returns a deep copy of the output parameter configurations map. Both the
// map itself and each nested Params value are cloned, so the caller may
// safely modify the returned map and its entries without affecting the
// internal state of this configuration. Nil and empty placeholder entries are
// skipped and do not appear in the returned map.
//
// Returns:
//   - map[int]Params: A deep copy of the map containing the output
//     parameter configurations.
func (o *mdl) GetOutput() map[int]Params {
	o.mx.RLock()
	defer o.mx.RUnlock()

	n := make(map[int]Params)

	for _, k := range slices.Sorted(maps.Keys(o.out)) {
		if o.out[k] != nil && !o.out[k].IsEmpty() {
			n[k] = o.out[k].Clone()
		}
	}

	return n
}

// SetOutput sets the map of the output parameter configurations.
//
// This method replaces the current output map with a copy of the provided
// map. The nil parameters in the provided map are copied as-is.
//
// Parameters:
//   - p: A map of Params instances to set as the output parameters.
func (o *mdl) SetOutput(p map[int]Params) {
	o.mx.Lock()
	defer o.mx.Unlock()

	o.out = make(map[int]Params, len(p))
	maps.Copy(o.out, p)
}

// UpdOutput updates the output parameter configuration at index i.
//
// If the output map is empty, it is initialized. If an entry already exists at
// index i, its value is replaced with the provided parameter configuration.
// If no entry exists at index i, the map is not modified.
//
// Parameters:
//   - i: The index of the output parameter to update.
//   - p: The Params instance to set at index i.
func (o *mdl) UpdOutput(i int, p Params) {
	o.mx.Lock()
	defer o.mx.Unlock()

	if len(o.out) < 1 {
		o.out = make(map[int]Params)
	}

	if _, k := o.out[i]; k {
		o.out[i] = p
	}
}

// DelOutput removes all the output parameter configurations.
//
// This method clears all the output parameter configurations by setting the
// map to nil. After calling this method, the output map is empty and the
// configuration does not hold any reference to the removed parameters
// anymore.
func (o *mdl) DelOutput() {
	o.mx.Lock()
	defer o.mx.Unlock()

	o.out = nil
}

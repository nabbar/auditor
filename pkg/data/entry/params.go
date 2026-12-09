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

package entry

import (
	"maps"
	"slices"

	audids "github.com/nabbar/auditor/pkg/data/id"
	audprm "github.com/nabbar/auditor/pkg/data/params"
	"github.com/nabbar/auditor/pkg/tools"
	"github.com/nabbar/auditor/pkg/uxi"
)

// GetInputs returns the input parameters for this code entry.
//
// The returned map holds all the parameter definitions that are associated
// with this code element, and that describe the arguments it accepts. The
// parameters are keyed by their position in the function signature.
//
// A copy of the internal map is returned, and each parameter value is
// cloned, so the caller may safely modify the returned map and its entries
// without affecting the entry.
//
// Returns:
//   - map[int]audprm.Params: A map of input parameters keyed by position.
func (o *mdl) GetInputs() map[int]audprm.Params {
	o.mx.RLock()
	defer o.mx.RUnlock()

	var n = make(map[int]audprm.Params)

	for _, i := range slices.Sorted(maps.Keys(o.inp)) {
		if o.inp[i] != nil && !o.inp[i].IsEmpty() {
			n[i] = o.inp[i].Clone()
		}
	}

	return n
}

// GetOutputs returns the output parameters for this code entry.
//
// The returned map holds all the parameter definitions that are associated
// with this code element, and that describe the values it produces. The
// parameters are keyed by their position in the function signature.
//
// A copy of the internal map is returned, and each parameter value is
// cloned, so the caller may safely modify the returned map and its entries
// without affecting the entry.
//
// Returns:
//   - map[int]audprm.Params: A map of output parameters keyed by position.
func (o *mdl) GetOutputs() map[int]audprm.Params {
	o.mx.RLock()
	defer o.mx.RUnlock()

	var n = make(map[int]audprm.Params)

	for _, i := range slices.Sorted(maps.Keys(o.out)) {
		if o.out[i] != nil && !o.out[i].IsEmpty() {
			n[i] = o.out[i].Clone()
		}
	}

	return n
}

// GetDepend returns the resolved dependencies of this code entry.
//
// The dependencies are stored as identifiers and are resolved on demand
// through the resolver that has been registered with RegisterGetEntry. The
// identifiers that are zero, and the identifiers that cannot be resolved,
// are skipped.
//
// Note:
//   - When no resolver has been registered, the internal getEntry function
//     returns nil, so entries that cannot be resolved are silently skipped.
//
// Returns:
//   - []Entry: A slice of Entry instances representing the dependencies of
//     this code entry.
func (o *mdl) GetDepend() []Entry {

	var (
		l = o.GetDependIds()
		r = make([]Entry, 0, len(l))
	)

	if len(l) == 0 {
		return r
	}

	for i := range l {
		if l[i] == 0 {
			continue
		} else if v := getEntry(l[i]); v == nil {
			continue
		} else {
			r = append(r, v)
		}
	}

	return r
}

// GetDependIds returns the identifiers of the dependencies of this code
// entry.
//
// The returned slice is a copy of the internal one, so that the caller cannot
// alter the state of the entry by modifying it.
//
// Returns:
//   - []audids.ID: A slice of identifiers representing the dependencies of
//     this code entry.
func (o *mdl) GetDependIds() []audids.ID {
	o.mx.RLock()
	defer o.mx.RUnlock()
	p := make([]audids.ID, len(o.dep))
	copy(p, o.dep)
	return p
}

// GetInput returns a deep copy of the input parameter at the given position.
//
// If no parameter exists at the given position, or if the stored parameter is
// nil or empty, nil is returned. The access is protected by a read lock.
//
// Parameters:
//   - i: The position of the input parameter.
//
// Returns:
//   - audprm.Params: A deep copy of the input parameter, or nil when the
//     position is absent or the stored parameter is nil or empty.
func (o *mdl) GetInput(i int) audprm.Params {
	o.mx.RLock()
	defer o.mx.RUnlock()

	if v, k := o.inp[i]; k && v != nil && !v.IsEmpty() {
		return v.Clone()
	}

	return nil
}

// GetOutput returns a deep copy of the output parameter at the given position.
//
// If no parameter exists at the given position, or if the stored parameter is
// nil or empty, nil is returned. The access is protected by a read lock.
//
// Parameters:
//   - i: The position of the output parameter.
//
// Returns:
//   - audprm.Params: A deep copy of the output parameter, or nil when the
//     position is absent or the stored parameter is nil or empty.
func (o *mdl) GetOutput(i int) audprm.Params {
	o.mx.RLock()
	defer o.mx.RUnlock()

	if v, k := o.out[i]; k && v != nil && !v.IsEmpty() {
		return v.Clone()
	}

	return nil
}

// SetInputs replaces all input parameters of this code entry with the
// provided map.
//
// The provided map is copied, so subsequent modifications to the original map
// do not affect the entry. The access is protected by a write lock.
//
// Parameters:
//   - p: The map of input parameters, keyed by position.
func (o *mdl) SetInputs(p map[int]audprm.Params) {
	o.mx.Lock()
	defer o.mx.Unlock()

	o.inp = make(map[int]audprm.Params)
	maps.Copy(o.inp, p)
}

// AddInput appends a single input parameter to this code entry.
//
// The parameter is stored at the next available position: position 0 when the
// entry holds no input parameter yet, otherwise one past the highest existing
// position, so an existing parameter is never overwritten even when the map
// is sparse (regression guard B36). The access is protected by a write lock.
//
// Parameters:
//   - p: The input parameter to add.
func (o *mdl) AddInput(p audprm.Params) {
	o.mx.Lock()
	defer o.mx.Unlock()

	if len(o.inp) < 1 {
		o.inp = make(map[int]audprm.Params)
		o.inp[0] = p
		return
	}

	o.inp[tools.GetMaxSlices(maps.Keys(o.inp))+1] = p
}

// SetOutputs replaces all output parameters of this code entry with the
// provided map.
//
// The provided map is copied, so subsequent modifications to the original map
// do not affect the entry. The access is protected by a write lock.
//
// Parameters:
//   - p: The map of output parameters, keyed by position.
func (o *mdl) SetOutputs(p map[int]audprm.Params) {
	o.mx.Lock()
	defer o.mx.Unlock()

	o.out = make(map[int]audprm.Params)
	maps.Copy(o.out, p)
}

// AddOutput appends a single output parameter to this code entry.
//
// The parameter is stored at the next available position: position 0 when the
// entry holds no output parameter yet, otherwise one past the highest existing
// position, so an existing parameter is never overwritten even when the map
// is sparse (regression guard B36). The access is protected by a write lock.
//
// Parameters:
//   - p: The output parameter to add.
func (o *mdl) AddOutput(p audprm.Params) {
	o.mx.Lock()
	defer o.mx.Unlock()

	if len(o.out) < 1 {
		o.out = make(map[int]audprm.Params)
		o.out[0] = p
		return
	}

	o.out[tools.GetMaxSlices(maps.Keys(o.out))+1] = p
}

// AddDepend adds one or more dependency identifiers to this code entry.
//
// Duplicate identifiers are deduplicated: if an identifier already exists, it
// is not added again. Zero identifiers are ignored. The access is protected by
// a write lock.
//
// Parameters:
//   - f: One or more dependency identifiers to add.
func (o *mdl) AddDepend(f ...audids.ID) {
	o.mx.Lock()
	defer o.mx.Unlock()

	var c = make(map[audids.ID]bool)
	for _, v := range o.dep {
		c[v] = true
	}

	for i := range f {
		if f[i] != 0 {
			c[f[i]] = true
		}
	}

	o.dep = slices.Collect(maps.Keys(c))
}

// UpdInput updates the input parameter at the given position.
//
// If no parameter exists at the given position, the call is a no-op. The
// access is protected by a write lock.
//
// Parameters:
//   - i: The position of the input parameter to update.
//   - p: The new input parameter.
func (o *mdl) UpdInput(i int, p audprm.Params) {
	o.mx.Lock()
	defer o.mx.Unlock()

	if len(o.inp) < 1 {
		return
	}

	if _, k := o.inp[i]; !k {
		return
	}

	o.inp[i] = p
}

// UpdOutput updates the output parameter at the given position.
//
// If no parameter exists at the given position, the call is a no-op. The
// access is protected by a write lock.
//
// Parameters:
//   - i: The position of the output parameter to update.
//   - p: The new output parameter.
func (o *mdl) UpdOutput(i int, p audprm.Params) {
	o.mx.Lock()
	defer o.mx.Unlock()

	if len(o.out) < 1 {
		return
	}

	if _, k := o.out[i]; !k {
		return
	}

	o.out[i] = p
}

// DelInputs removes all input parameters from this code entry.
//
// The internal map is replaced with a new empty map. The access is protected
// by a write lock.
func (o *mdl) DelInputs() {
	o.mx.Lock()
	defer o.mx.Unlock()

	o.inp = make(map[int]audprm.Params)
}

// DelOutputs removes all output parameters from this code entry.
//
// The internal map is replaced with a new empty map. The access is protected
// by a write lock.
func (o *mdl) DelOutputs() {
	o.mx.Lock()
	defer o.mx.Unlock()

	o.out = make(map[int]audprm.Params)
}

// DelDepend removes specific dependencies by ID from this code entry.
//
// If one or more IDs are provided, only the dependencies that match are
// removed. Zero-valued IDs are always filtered out from the dependency list
// regardless of whether IDs are provided. If no IDs are provided, all
// dependencies are removed. The access is protected by a write lock.
//
// Parameters:
//   - id: One or more dependency IDs to remove. If empty, all dependencies
//     are removed.
func (o *mdl) DelDepend(id ...audids.ID) {
	o.mx.Lock()
	defer o.mx.Unlock()

	if o.dep == nil {
		return
	}

	if len(id) < 1 {
		o.dep = make([]audids.ID, 0)
		return
	}

	var n = make([]audids.ID, 0, len(o.dep))

	for j := range o.dep {
		if o.dep[j] == 0 {
			continue
		}

		if !slices.Contains(id, o.dep[j]) {
			n = append(n, o.dep[j])
		}
	}

	o.dep = n
}

// GetDependTree returns a dependency tree of this code entry.
//
// The result is a map keyed by position (uint64) that contains all entries
// that this entry depends on, recursively. The entries are ordered in
// post-order so that all dependencies appear before the entries that depend
// on them. Cycles are detected and handled: both same-package recursion and
// cross-package circularity skip the back edge; the only difference is the
// log level when a manager is provided (Info for same-package recursion,
// Warning for cross-package circularity). The UI variants log, the plain
// function does not.
//
// Returns:
//   - map[uint64]Entry: A map of entries keyed by position in the dependency tree.
func (o *mdl) GetDependTree() map[uint64]Entry {
	return o.GetDependTreeUI(nil)
}

// GetDependTreeUI is the same as GetDependTree but accepts a logging manager
// for verbose output during the traversal.
//
// When the manager is not nil, informational messages are logged when entries
// are added to the tree, and warnings are logged when circular dependencies
// between packages are detected.
//
// Parameters:
//   - mgr: A logging manager for verbose output. If nil, no logging is performed.
//
// Returns:
//   - map[uint64]Entry: A map of entries keyed by position in the dependency tree.
func (o *mdl) GetDependTreeUI(mgr uxi.Manager) map[uint64]Entry {
	var (
		cnt uint64
		sub func(caller Entry, ent Entry)

		res  = make(map[uint64]Entry)
		done = make(map[audids.ID]struct{}) // already placed in the result (anti-duplicate)
		path = make(map[audids.ID]struct{}) // DFS stack (anti-cycle)
	)

	sub = func(caller Entry, ent Entry) {
		if ent == nil || ent.IsEmpty() || ent.GetID() == 0 {
			return
		}

		id := ent.GetID()

		if _, ok := done[id]; ok {
			// already ordered: no duplication
			return
		}

		if _, ok := path[id]; ok {
			// back edge caller -> ent: recursion or circularity?
			if mgr != nil {
				var (
					pd = ent.GetPkg()    // package of the re-entered dependency
					pe = caller.GetPkg() // package of the caller
				)

				if caller != nil && pd != nil && pe != nil && pd.GetID() == pe.GetID() {
					// same package: indirect recursive call, normal situation
					mgr.Info("[Entry %s (id %d)][GetDependTreeUI] recursive call with %s (id %d) in same package %s", caller.GetFullPath(), caller.GetID(), ent.GetFullPath(), ent.GetID(), pd.GetFullPath())
				} else {
					// the back edge crosses two different packages:
					// real circularity between packages, to be reported
					mgr.Warning("[Entry %s (id %d)][GetDependTreeUI] circular dependency between packages with %s (id %d)", caller.GetFullPath(), caller.GetID(), ent.GetFullPath(), ent.GetID())
				}
			}

			return
		}

		path[id] = struct{}{}

		for _, d := range ent.GetDepend() {
			sub(ent, d)
		}

		delete(path, id)

		// post-order: all dependencies are already in the result
		done[id] = struct{}{}

		if caller != nil {
			if mgr != nil {
				if caller != nil {
					mgr.Info("[Entry %s (id %d)][GetDependTreeUI] Add entry to position %d for caller %s (id %d)", ent.GetFullPath(), id, cnt, caller.GetFullPath(), caller.GetID())
				} else {
					mgr.Info("[Entry %s (id %d)][GetDependTreeUI] Add entry to position %d", ent.GetFullPath(), id, cnt)
				}
			}

			res[cnt] = ent
			cnt++
		}
	}

	sub(nil, o)
	return res
}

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
	audrep "github.com/nabbar/auditor/pkg/data/reports"
	audsts "github.com/nabbar/auditor/pkg/data/status"
	audtps "github.com/nabbar/auditor/pkg/data/types"
	audtls "github.com/nabbar/auditor/pkg/tools"
)

// GetID returns the unique identifier of this code entry.
//
// The identifier is a globally unique value derived from the full path of the
// package and the name of the code element. It is used to reference this entry
// across the auditor data model, for example when storing dependencies or
// resolving cross-references.
//
// The access is protected by a read lock.
//
// Returns:
//   - audids.ID: The unique identifier of this code entry.
func (o *mdl) GetID() audids.ID {
	o.mx.RLock()
	defer o.mx.RUnlock()

	return o.id
}

// IsEmpty returns true when the entry is considered empty or uninitialized.
//
// An entry is empty when any of the following conditions holds:
//   - The ID is zero or less than 1 (the ID type is uint64, so it cannot be
//     negative).
//   - The name is an empty string.
//   - The name is identical to the full path, which occurs when the package
//     path is empty (the full path then defaults to the name alone); an empty
//     name is already covered by the previous condition.
//
// Returns:
//   - bool: true if the entry is empty or uninitialized, false otherwise.
func (o *mdl) IsEmpty() bool {
	fn := o.GetFullPath()
	ln := o.GetName()
	return o.GetID() < 1 || len(ln) < 1 || ln == fn
}

// IsEqual compares this entry with another for content equality.
//
// The comparison is content-based, not identity-based: two entries built
// independently of the same coordinates but holding different data are
// reported as different. The following fields are compared:
//   - ID and package ID.
//   - Name.
//   - Code type and type string, compared through their formatted string
//     representation (GetTypeString).
//   - Input and output parameters, compared by their string representation
//     (via audtls.GetSliceStringer).
//   - Dependency identifiers, compared as sets.
//   - Vendor status.
//   - Source content, compared through Source.IsEqual.
//
// If either entry is empty, the result is false.
//
// Note: two vendor entries sharing the same identity are considered equal
// regardless of their source content.
//
// Parameters:
//   - f: The Entry to compare against.
//
// Returns:
//   - bool: true if the entries are equal, false otherwise.
func (o *mdl) IsEqual(f Entry) bool {
	if o.IsEmpty() || f.IsEmpty() || o.GetID() != f.GetID() || o.GetPkgId() != f.GetPkgId() {
		return false
	}

	if o.GetName() != f.GetName() || o.GetTypeString() != f.GetTypeString() {
		return false
	}

	if !maps.Equal(audtls.GetSliceStringer(o.GetInputs()), audtls.GetSliceStringer(f.GetInputs())) {
		return false
	}

	if !maps.Equal(audtls.GetSliceStringer(o.GetOutputs()), audtls.GetSliceStringer(f.GetOutputs())) {
		return false
	}

	var (
		ido = make(map[audids.ID]bool)
		ide = make(map[audids.ID]bool)
	)

	for _, i := range o.GetDependIds() {
		ido[i] = true
	}

	for _, i := range f.GetDependIds() {
		ide[i] = true
	}

	if !maps.Equal(ido, ide) {
		return false
	}

	if v := o.IsVendor(); v != f.IsVendor() {
		return false
	} else if v {
		// if both local and new are vendor, so not compare source
		return true
	}

	if !o.GetSource().IsEqual(f.GetSource()) {
		return false
	}

	return true
}

// Merge updates this entry with the data from another entry of the same
// identity.
//
// It is used to refresh a stored entry with a freshly parsed version of the
// same code element. The merge preserves the receiver's identity (ID, package
// ID, name) and selectively updates the content:
//   - If the type string is non-empty and the code type is not EntryNone, and
//     both the type string and the code type differ from the current entry, the
//     type and type string are updated.
//   - The source code is merged using Source.Merge.
//   - If the source has input parameters, they replace the receiver's input
//     parameters entirely; otherwise the receiver's input parameters are set to
//     nil.
//   - If the source has output parameters, they replace the receiver's output
//     parameters entirely; otherwise the receiver's output parameters are set
//     to nil.
//   - If the source has dependencies, they replace the receiver's dependencies
//     entirely; otherwise the receiver's dependencies are set to nil.
//   - If the summary is non-empty and differs, it is updated.
//   - If the status is not None and differs, the receiver's status is updated
//     by OR-ing the source status bits.
//   - Reports with non-empty content from the source are added to the
//     receiver's report map, overwriting any existing report with the same
//     name.
//
// Merge returns false when the type assertion fails, when the two entries do
// not designate the same element (different ID, package ID, or name), or when
// the package resolver returns nil or an empty package for the entry's package
// ID.
//
// Parameters:
//   - f: The entry to merge data from. Must be of type *mdl.
//
// Returns:
//   - bool: true if the merge was successful, false otherwise.
func (o *mdl) Merge(f any) bool {
	var (
		k bool
		e *mdl
	)

	e, k = f.(*mdl)
	if !k {
		return false
	}

	o.mx.Lock()
	defer o.mx.Unlock()

	e.mx.RLock()
	defer e.mx.RUnlock()

	if e.id != o.id {
		return false
	}

	if e.pk != o.pk {
		return false
	}

	if e.nm != o.nm {
		return false
	}

	if p := getPackage(o.pk); p == nil || p.IsEmpty() {
		return false
	}

	if len(e.ts) > 0 && e.tc != audtps.EntryNone && e.ts != o.ts && e.tc != o.tc {
		o.tc = e.tc
		o.ts = e.ts
	}

	o.src.Merge(e.src)

	if len(e.inp) > 0 {
		n := make(map[int]audprm.Params, len(e.inp))
		maps.Copy(n, e.inp)
		o.inp = n
	} else {
		o.inp = nil
	}

	if len(e.out) > 0 {
		n := make(map[int]audprm.Params, len(e.out))
		maps.Copy(n, e.out)
		o.out = n
	} else {
		o.out = nil
	}

	if len(e.dep) > 0 {
		n := make([]audids.ID, len(e.dep))
		copy(n, e.dep)
		o.dep = n
	} else {
		o.dep = nil
	}

	if len(e.sum) > 0 && e.sum != o.sum {
		o.sum = e.sum
	}

	if e.sts != audsts.None && e.sts != o.sts {
		o.sts = o.sts | e.sts
	}

	if o.rep == nil {
		o.rep = make(map[string]audrep.Report)
	}

	for _, i := range e.rep {
		if len(i.Content) > 0 {
			o.rep[i.Name] = i
		}
	}

	return true
}

// SetStatus sets the status of this code entry to the given value.
//
// This function overwrites the current status with the provided value. It is
// used to update the processing state of the entry, for example after a
// parsing or analysis phase completes. The access is protected by a write
// lock.
//
// Parameters:
//   - s: The new status value.
func (o *mdl) SetStatus(s audsts.Status) {
	o.mx.Lock()
	defer o.mx.Unlock()

	o.sts = s
}

// GetStatus returns the current status of this code entry.
//
// The status is a bit-field that tracks the completion of processing phases
// such as parsing, vendor resolution, analysis, and audit reports. The access
// is protected by a read lock.
//
// Returns:
//   - audsts.Status: The current status of this code entry.
func (o *mdl) GetStatus() audsts.Status {
	o.mx.RLock()
	defer o.mx.RUnlock()

	return o.sts
}

// SetSummary sets the summary description of this code entry.
//
// The summary is a free-form string that provides a concise overview of the
// code element's purpose and functionality. It is typically generated during
// the analysis phase. The access is protected by a write lock.
//
// Parameters:
//   - p: The new summary string.
func (o *mdl) SetSummary(p string) {
	o.mx.Lock()
	defer o.mx.Unlock()

	o.sum = p
}

// GetSummary returns the summary description of this code entry.
//
// The summary is a free-form string that provides a concise overview of the
// code element's purpose and functionality. The access is protected by a read
// lock.
//
// Returns:
//   - string: The summary description of this code entry.
func (o *mdl) GetSummary() string {
	o.mx.RLock()
	defer o.mx.RUnlock()

	return o.sum
}

// SetReports adds or updates a report associated with this code entry.
//
// The report is stored in a map keyed by the report name. If a report with the
// same name already exists, it is overwritten. If the internal map is nil, it is
// allocated on demand. The access is protected by a write lock.
//
// Parameters:
//   - r: The report to add or update.
func (o *mdl) SetReports(r audrep.Report) {
	o.mx.Lock()
	defer o.mx.Unlock()

	if len(o.rep) < 1 {
		o.rep = make(map[string]audrep.Report)
	}

	o.rep[r.Name] = r
}

// DelReports removes a specific report by name from this code entry.
//
// If the name is empty, all reports associated with this entry are removed by
// replacing the internal map with a new empty map. Otherwise only the report
// with the given name is deleted. The access is protected by a write lock.
//
// Parameters:
//   - name: The name of the report to remove. If empty, all reports are removed.
func (o *mdl) DelReports(name string) {
	o.mx.Lock()
	defer o.mx.Unlock()

	if len(name) < 1 {
		o.rep = make(map[string]audrep.Report)
	} else {
		delete(o.rep, name)
	}
}

// GetReports returns the report with the given name from this code entry.
//
// If no report with the specified name exists, the zero value of audrep.Report
// is returned. The access is protected by a read lock.
//
// Parameters:
//   - name: The name of the report to retrieve.
//
// Returns:
//   - audrep.Report: The report with the specified name, or the zero value if not found.
func (o *mdl) GetReports(name string) audrep.Report {
	o.mx.RLock()
	defer o.mx.RUnlock()

	return o.rep[name]
}

// LstReports returns all reports associated with this code entry.
//
// The reports are collected from the internal map and returned as a slice. The
// order of the reports in the slice is not deterministic because maps in Go have
// no guaranteed iteration order. The access is protected by a read lock.
//
// Returns:
//   - []audrep.Report: A slice containing all reports associated with this code entry.
func (o *mdl) LstReports() []audrep.Report {
	o.mx.RLock()
	defer o.mx.RUnlock()

	return slices.Collect(maps.Values(o.rep))
}

// SetStatusNone resets the status to None, clearing all processing phase bits.
//
// After this call, the status is zero, meaning that no processing phase is
// active. The access is protected by a write lock.
func (o *mdl) SetStatusNone() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.SetNone()
}

// SetStatusParsed sets the Parsed bit (bit 0) to indicate that AST parsing
// has completed for this code entry.
//
// The access is protected by a write lock.
func (o *mdl) SetStatusParsed() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.SetParsed()
}

// SetStatusVendor sets the Vendor bit (bit 1) to indicate that AST vendor
// resolution has completed for this entry.
//
// The access is protected by a write lock.
func (o *mdl) SetStatusVendor() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.SetVendor()
}

// SetStatusAnalyzed sets the Analyzed bit (bit 2) to indicate that summary
// analysis has completed for this code entry.
//
// The access is protected by a write lock.
func (o *mdl) SetStatusAnalyzed() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.SetAnalyzed()
}

// SetStatusAudited1 sets the Audited1 bit (bit 3) to indicate that the first
// audit report has been generated for this code entry.
//
// The access is protected by a write lock.
func (o *mdl) SetStatusAudited1() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.SetAudited1()
}

// SetStatusAudited2 sets the Audited2 bit (bit 4) to indicate that the second
// audit report has been generated for this code entry.
//
// The access is protected by a write lock.
func (o *mdl) SetStatusAudited2() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.SetAudited2()
}

// SetStatusAudited3 sets the Audited3 bit (bit 5) to indicate that the third
// audit report has been generated for this code entry.
//
// The access is protected by a write lock.
func (o *mdl) SetStatusAudited3() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.SetAudited3()
}

// SetStatusAudited4 sets the Audited4 bit (bit 6) to indicate that the fourth
// audit report has been generated for this code entry.
//
// The access is protected by a write lock.
func (o *mdl) SetStatusAudited4() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.SetAudited4()
}

// SetStatusOutdated sets the Outdated bit (bit 7) to flag this code entry as
// out of date.
//
// The access is protected by a write lock.
func (o *mdl) SetStatusOutdated() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.SetOutdated()
}

// UnSetStatusParsed clears the Parsed bit (bit 0) from the status.
//
// Other status bits remain unchanged. The access is protected by a write lock.
func (o *mdl) UnSetStatusParsed() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.UnSetParsed()
}

// UnSetStatusVendor clears the Vendor bit (bit 1) from the status.
//
// Other status bits remain unchanged. The access is protected by a write lock.
func (o *mdl) UnSetStatusVendor() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.UnSetVendor()
}

// UnSetStatusAnalyzed clears the Analyzed bit (bit 2) from the status.
//
// Other status bits remain unchanged. The access is protected by a write lock.
func (o *mdl) UnSetStatusAnalyzed() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.UnSetAnalyzed()
}

// UnSetStatusAudited1 clears the Audited1 bit (bit 3) from the status.
//
// Other status bits remain unchanged. The access is protected by a write lock.
func (o *mdl) UnSetStatusAudited1() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.UnSetAudited1()
}

// UnSetStatusAudited2 clears the Audited2 bit (bit 4) from the status.
//
// Other status bits remain unchanged. The access is protected by a write lock.
func (o *mdl) UnSetStatusAudited2() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.UnSetAudited2()
}

// UnSetStatusAudited3 clears the Audited3 bit (bit 5) from the status.
//
// Other status bits remain unchanged. The access is protected by a write lock.
func (o *mdl) UnSetStatusAudited3() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.UnSetAudited3()
}

// UnSetStatusAudited4 clears the Audited4 bit (bit 6) from the status.
//
// Other status bits remain unchanged. The access is protected by a write lock.
func (o *mdl) UnSetStatusAudited4() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.UnSetAudited4()
}

// UnSetStatusOutdated clears the Outdated bit (bit 7) from the status.
//
// Other status bits remain unchanged. The access is protected by a write lock.
func (o *mdl) UnSetStatusOutdated() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.UnSetOutdated()
}

// IsStatusNone returns true when all status bits are cleared.
//
// This function checks whether the status is zero, indicating that no
// processing phase is currently active on this code entry. The access is
// protected by a read lock.
//
// Returns:
//   - bool: true if the status equals zero (no active phases), false otherwise
func (o *mdl) IsStatusNone() bool {
	o.mx.RLock()
	defer o.mx.RUnlock()
	return o.sts.IsNone()
}

// IsStatusParsed returns true if the Parsed bit (bit 0) is set.
//
// The Parsed bit indicates that AST parsing has completed for this code
// entry. The access is protected by a read lock.
//
// Returns:
//   - bool: true if the Parsed bit is set, false otherwise
func (o *mdl) IsStatusParsed() bool {
	o.mx.RLock()
	defer o.mx.RUnlock()
	return o.sts.IsParsed()
}

// IsStatusVendor returns true if the Vendor bit (bit 1) is set.
//
// The Vendor bit indicates that AST vendor resolution has completed for
// this entry.
//
// The access is protected by a read lock.
//
// Returns:
//   - bool: true if the Vendor bit is set, false otherwise
func (o *mdl) IsStatusVendor() bool {
	o.mx.RLock()
	defer o.mx.RUnlock()
	return o.sts.IsVendor()
}

// IsStatusAnalyzed returns true if the Analyzed bit (bit 2) is set.
//
// The Analyzed bit indicates that summary analysis has completed for this
// code entry. The access is protected by a read lock.
//
// Returns:
//   - bool: true if the Analyzed bit is set, false otherwise
func (o *mdl) IsStatusAnalyzed() bool {
	o.mx.RLock()
	defer o.mx.RUnlock()
	return o.sts.IsAnalyzed()
}

// IsStatusAudited1 returns true if the Audited1 bit (bit 3) is set.
//
// The Audited1 bit indicates that the first audit report has been generated
// for this code entry. The access is protected by a read lock.
//
// Returns:
//   - bool: true if the Audited1 bit is set, false otherwise
func (o *mdl) IsStatusAudited1() bool {
	o.mx.RLock()
	defer o.mx.RUnlock()
	return o.sts.IsAudited1()
}

// IsStatusAudited2 returns true if the Audited2 bit (bit 4) is set.
//
// The Audited2 bit indicates that the second audit report has been generated
// for this code entry. The access is protected by a read lock.
//
// Returns:
//   - bool: true if the Audited2 bit is set, false otherwise
func (o *mdl) IsStatusAudited2() bool {
	o.mx.RLock()
	defer o.mx.RUnlock()
	return o.sts.IsAudited2()
}

// IsStatusAudited3 returns true if the Audited3 bit (bit 5) is set.
//
// The Audited3 bit indicates that the third audit report has been generated
// for this code entry. The access is protected by a read lock.
//
// Returns:
//   - bool: true if the Audited3 bit is set, false otherwise
func (o *mdl) IsStatusAudited3() bool {
	o.mx.RLock()
	defer o.mx.RUnlock()
	return o.sts.IsAudited3()
}

// IsStatusAudited4 returns true if the Audited4 bit (bit 6) is set.
//
// The Audited4 bit indicates that the fourth audit report has been generated
// for this code entry. The access is protected by a read lock.
//
// Returns:
//   - bool: true if the Audited4 bit is set, false otherwise
func (o *mdl) IsStatusAudited4() bool {
	o.mx.RLock()
	defer o.mx.RUnlock()
	return o.sts.IsAudited4()
}

// IsStatusOutdated returns true if the Outdated bit (bit 7) is set.
//
// The Outdated bit indicates that this code entry has been flagged as out of
// date. The access is protected by a read lock.
//
// Returns:
//   - bool: true if the Outdated bit is set, false otherwise
func (o *mdl) IsStatusOutdated() bool {
	o.mx.RLock()
	defer o.mx.RUnlock()
	return o.sts.IsOutdated()
}

// GetParentId returns the identifier of the parent of this code entry.
//
// The parent of a code entry is the package that contains it. This method
// delegates to GetPkgId. The identifier is returned so that the hierarchy of
// the data model can be walked upwards.
//
// Returns:
//   - audids.ID: The identifier of the containing package.
func (o *mdl) GetParentId() audids.ID {
	return o.GetPkgId()
}

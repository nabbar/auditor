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

package mod

import (
	"maps"
	"slices"

	audids "github.com/nabbar/auditor/pkg/data/id"
	audrep "github.com/nabbar/auditor/pkg/data/reports"
	audsts "github.com/nabbar/auditor/pkg/data/status"
)

// GetID returns the unique identifier for this module.
//
// The ID is derived from the module path via audids.GenID at construction time
// and remains constant for the lifetime of the module, except when overwritten
// by unmarshaling (the unmarshalers restore the stored identifier). It can be
// used as a stable key in maps, databases, or any data structure that requires
// a reliable identifier.
//
// Returns:
//   - audids.ID: the unique identifier for this module instance.
func (o *mdl) GetID() audids.ID {
	o.mx.RLock()
	defer o.mx.RUnlock()

	return o.id
}

// IsEmpty reports whether the module is empty or uninitialized.
//
// It returns true if any of the following conditions hold:
//   - The module ID is less than 1 (invalid or unset).
//   - The module path is empty (zero length).
//   - The module is not vendored and has no associated file path.
//
// Use IsEmpty to validate that a Module instance contains sufficient data
// before performing operations that require a well-formed module.
//
// Returns:
//   - bool: true if the module is considered empty or uninitialized.
func (o *mdl) IsEmpty() bool {
	return o.GetID() < 1 || len(o.GetMod()) < 1 || (!o.IsVendor() && len(o.GetFile()) < 1)
}

// IsEqual reports whether this module is equivalent to another module f.
//
// Two modules are considered equal when all of the following hold:
//   - Neither module is empty (IsEmpty returns false for both).
//   - Their IDs match.
//   - Their module paths match.
//   - Their file paths match.
//   - Their vendor status matches.
//
// Note:
//   - The vendor status of the two modules is compared: both must have the
//     same vendor status (both vendored or both not vendored) for the modules
//     to be equal.
//
// IsEqual is useful for the deduplication and the comparison operations in
// the module management systems.
//
// Parameters:
//   - f: the Module instance to compare against.
//
// Returns:
//   - bool: true if both modules are equal, false otherwise.
func (o *mdl) IsEqual(f Module) bool {
	if o.IsEmpty() || f.IsEmpty() {
		return false
	}

	return o.GetID() == f.GetID() && o.GetMod() == f.GetMod() && o.GetFile() == f.GetFile() && o.IsVendor() == f.IsVendor()
}

// Merge updates this module with data from another module f.
//
// Merge performs the following operations:
//  1. Type-asserts f to *mdl; returns false if the assertion fails or if f is
//     nil.
//  2. Verifies that both modules share the same ID and the same module path;
//     returns false if they differ, since a merge across two different
//     modules is not supported.
//  3. If the path of the file of the source is not empty and differs, the
//     path of the file of the receiver is updated with the one of the
//     source. The vendor status is not stored, it is computed by IsVendor
//     from that path. An empty path of the file of the source never erases
//     the path of the file of the receiver.
//  4. If the summary of the source is not empty and differs, the summary of
//     the receiver is updated.
//  5. If the status of the source is not audsts.None and differs, the status
//     of the receiver is merged with a bitwise OR with the status of the
//     source, so a merge only adds status bits and never removes the bits of
//     the receiver.
//  6. Copies all the non-empty reports of the source module into the report
//     map of the receiver, overwriting any existing report with the same
//     name.
//  7. Appends the languages of the source that are not already held by the
//     receiver.
func (o *mdl) Merge(f any) bool {
	var (
		k bool
		m *mdl
	)

	if m, k = f.(*mdl); !k || m == nil {
		return false
	}

	o.mx.Lock()
	defer o.mx.Unlock()

	m.mx.RLock()
	defer m.mx.RUnlock()

	if m.id != o.id {
		return false
	}

	if m.mod != o.mod {
		return false
	}

	if len(m.fgm) > 0 && m.fgm != o.fgm {
		o.fgm = m.fgm
	}

	if len(m.sum) > 0 && m.sum != o.sum {
		o.sum = m.sum
	}

	if m.sts != audsts.None && m.sts != o.sts {
		o.sts = o.sts | m.sts
	}

	if o.rep == nil {
		o.rep = make(map[string]audrep.Report)
	}

	for _, i := range m.rep {
		if len(i.Content) > 0 {
			o.rep[i.Name] = i
		}
	}

	for _, i := range m.lng {
		if len(i) > 0 && !slices.Contains(o.lng, i) {
			o.lng = append(o.lng, i)
		}
	}

	return true
}

// SetStatus updates the lifecycle status of this module.
//
// The status indicates the module's current state within the audit or
// management process (e.g. Parsed, Analyzed, Outdated). The operation is
// thread-safe.
//
// Parameters:
//   - s: the new Status value to assign.
func (o *mdl) SetStatus(s audsts.Status) {
	o.mx.Lock()
	defer o.mx.Unlock()

	o.sts = s
}

// GetStatus returns the current lifecycle status of this module.
//
// The status value can be used to filter, prioritize, or classify modules
// based on their current condition in workflows.
//
// Returns:
//   - audsts.Status: the current status of this module instance.
func (o *mdl) GetStatus() audsts.Status {
	o.mx.RLock()
	defer o.mx.RUnlock()

	return o.sts
}

// SetSummary updates the summary description of this module.
//
// The summary provides a brief description of what the module represents
// or contains. It is useful in user interfaces or reports where quick
// identification of modules is needed. The operation is thread-safe.
//
// Parameters:
//   - p: the new summary text to assign.
func (o *mdl) SetSummary(p string) {
	o.mx.Lock()
	defer o.mx.Unlock()

	o.sum = p
}

// GetSummary returns the summary description of this module.
//
// The summary is a brief textual overview of the module's purpose or content.
// It does not represent a cryptographic checksum.
//
// Returns:
//   - string: the current summary description of this module instance.
func (o *mdl) GetSummary() string {
	o.mx.RLock()
	defer o.mx.RUnlock()

	return o.sum
}

// SetReports adds or replaces a report in the module's report collection.
//
// The report is stored under its Name key. If the report map is nil, it is
// initialized before insertion. This method is thread-safe.
//
// Parameters:
//   - r: the Report instance to add or update.
func (o *mdl) SetReports(r audrep.Report) {
	o.mx.Lock()
	defer o.mx.Unlock()

	if len(o.rep) < 1 {
		o.rep = make(map[string]audrep.Report)
	}

	o.rep[r.Name] = r
}

// DelReports removes a specific report by name from this module.
//
// If the supplied name is non-empty, only the report with that name is removed.
// If the name is empty, all reports are cleared and the map is re-initialized.
// The operation is thread-safe.
//
// Parameters:
//   - name: the name of the report to remove; an empty string removes all reports.
func (o *mdl) DelReports(name string) {
	o.mx.Lock()
	defer o.mx.Unlock()

	if len(name) < 1 {
		o.rep = make(map[string]audrep.Report)
	} else {
		delete(o.rep, name)
	}
}

// GetReports returns the report with the specified name, or the zero value
// if no such report exists.
//
// Parameters:
//   - name: the name of the report to retrieve.
//
// Returns:
//   - audrep.Report: the requested report instance, or the zero value if not found.
func (o *mdl) GetReports(name string) audrep.Report {
	o.mx.RLock()
	defer o.mx.RUnlock()

	return o.rep[name]
}

// LstReports returns a slice of all reports associated with this module.
//
// The order of reports in the returned slice is not guaranteed and may vary
// between calls, since the underlying map iteration order is unspecified.
//
// Returns:
//   - []audrep.Report: a slice of all report instances associated with this module.
func (o *mdl) LstReports() []audrep.Report {
	o.mx.RLock()
	defer o.mx.RUnlock()

	return slices.Collect(maps.Values(o.rep))
}

// SetStatusNone clears all status bits for this module.
//
// This function resets the status to audsts.None, indicating that no
// processing phase is currently active. After this call, all status bits
// are cleared and the module returns to its initial lifecycle state.
// It ensures thread-safe access through write-lock protection.
func (o *mdl) SetStatusNone() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.SetNone()
}

// SetStatusParsed marks the AST parse phase as completed.
//
// This function sets bit 0 to indicate that the AST parsing phase has
// successfully completed for this module.
// It ensures thread-safe access through write-lock protection.
func (o *mdl) SetStatusParsed() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.SetParsed()
}

// SetStatusVendor marks the AST vendor resolution phase as completed.
//
// This function sets bit 1 to indicate that the AST vendor resolution
// phase has successfully completed for this module. The Vendor bit is
// set or cleared only by the explicit SetStatusVendor and
// UnSetStatusVendor calls. Merge only OR-combines the status bits and
// never aligns the Vendor bit with the file path.
// It ensures thread-safe access through write-lock protection.
func (o *mdl) SetStatusVendor() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.SetVendor()
}

// SetStatusAnalyzed marks the summary analysis phase as completed.
//
// This function sets bit 2 to indicate that the summary analysis phase
// has successfully completed for this module.
// It ensures thread-safe access through write-lock protection.
func (o *mdl) SetStatusAnalyzed() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.SetAnalyzed()
}

// SetStatusAudited1 marks the first audit report as generated.
//
// This function sets bit 3 to indicate that the first audit report
// has been generated for this module.
// It ensures thread-safe access through write-lock protection.
func (o *mdl) SetStatusAudited1() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.SetAudited1()
}

// SetStatusAudited2 marks the second audit report as generated.
//
// This function sets bit 4 to indicate that the second audit report
// has been generated for this module.
// It ensures thread-safe access through write-lock protection.
func (o *mdl) SetStatusAudited2() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.SetAudited2()
}

// SetStatusAudited3 marks the third audit report as generated.
//
// This function sets bit 5 to indicate that the third audit report
// has been generated for this module.
// It ensures thread-safe access through write-lock protection.
func (o *mdl) SetStatusAudited3() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.SetAudited3()
}

// SetStatusAudited4 marks the fourth audit report as generated.
//
// This function sets bit 6 to indicate that the fourth audit report
// has been generated for this module.
// It ensures thread-safe access through write-lock protection.
func (o *mdl) SetStatusAudited4() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.SetAudited4()
}

// SetStatusOutdated marks the item as out of date.
//
// This function sets bit 7 to indicate that this module has
// been flagged as out of date.
// It ensures thread-safe access through write-lock protection.
func (o *mdl) SetStatusOutdated() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.SetOutdated()
}

// UnSetStatusParsed clears the AST parse phase status bit.
//
// This function clears bit 0 from the module status, removing
// the indication that AST parsing has completed. Other status bits
// remain unchanged.
// It ensures thread-safe access through write-lock protection.
func (o *mdl) UnSetStatusParsed() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.UnSetParsed()
}

// UnSetStatusVendor clears the AST vendor resolution phase status bit.
//
// This function clears bit 1 from the module status, removing
// the indication that vendor resolution has completed. Other status
// bits remain unchanged.
// It ensures thread-safe access through write-lock protection.
func (o *mdl) UnSetStatusVendor() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.UnSetVendor()
}

// UnSetStatusAnalyzed clears the summary analysis phase status bit.
//
// This function clears bit 2 from the module status, removing
// the indication that summary analysis has completed. Other status
// bits remain unchanged.
// It ensures thread-safe access through write-lock protection.
func (o *mdl) UnSetStatusAnalyzed() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.UnSetAnalyzed()
}

// UnSetStatusAudited1 clears the first audit report status bit.
//
// This function clears bit 3 from the module status, removing
// the indication that the first audit report was generated. Other
// status bits remain unchanged.
// It ensures thread-safe access through write-lock protection.
func (o *mdl) UnSetStatusAudited1() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.UnSetAudited1()
}

// UnSetStatusAudited2 clears the second audit report status bit.
//
// This function clears bit 4 from the module status, removing
// the indication that the second audit report was generated. Other
// status bits remain unchanged.
// It ensures thread-safe access through write-lock protection.
func (o *mdl) UnSetStatusAudited2() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.UnSetAudited2()
}

// UnSetStatusAudited3 clears the third audit report status bit.
//
// This function clears bit 5 from the module status, removing
// the indication that the third audit report was generated. Other
// status bits remain unchanged.
// It ensures thread-safe access through write-lock protection.
func (o *mdl) UnSetStatusAudited3() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.UnSetAudited3()
}

// UnSetStatusAudited4 clears the fourth audit report status bit.
//
// This function clears bit 6 from the module status, removing
// the indication that the fourth audit report was generated. Other
// status bits remain unchanged.
// It ensures thread-safe access through write-lock protection.
func (o *mdl) UnSetStatusAudited4() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.UnSetAudited4()
}

// UnSetStatusOutdated clears the out of date status bit.
//
// This function clears bit 7 from the module status, removing
// the out of date flag. Other status bits remain unchanged.
// It ensures thread-safe access through write-lock protection.
func (o *mdl) UnSetStatusOutdated() {
	o.mx.Lock()
	defer o.mx.Unlock()
	o.sts = o.sts.UnSetOutdated()
}

// IsStatusNone returns true when all status bits are cleared.
//
// This function checks whether all status bits are zero, indicating
// that no processing phase is currently active on this module.
// It ensures thread-safe access through read-lock protection.
//
// Returns:
//   - bool: true if the status equals zero (no active phases), false otherwise
func (o *mdl) IsStatusNone() bool {
	o.mx.RLock()
	defer o.mx.RUnlock()
	return o.sts.IsNone()
}

// IsStatusParsed returns true if the AST parse phase bit is set.
//
// This function checks whether bit 0 (Parsed) is set, indicating that
// the AST parsing phase has completed for this module.
// It ensures thread-safe access through read-lock protection.
//
// Returns:
//   - bool: true if the Parsed bit is set, false otherwise
func (o *mdl) IsStatusParsed() bool {
	o.mx.RLock()
	defer o.mx.RUnlock()
	return o.sts.IsParsed()
}

// IsStatusVendor returns true if the AST vendor resolution bit is set.
//
// This function checks whether bit 1 (Vendor) is set, indicating that
// the AST vendor resolution phase has completed for this module. The
// Vendor bit is set or cleared only by the explicit SetStatusVendor and
// UnSetStatusVendor calls. Merge only OR-combines the status bits and
// never aligns the Vendor bit with the file path.
// It ensures thread-safe access through read-lock protection.
//
// Returns:
//   - bool: true if the Vendor bit is set, false otherwise
func (o *mdl) IsStatusVendor() bool {
	o.mx.RLock()
	defer o.mx.RUnlock()
	return o.sts.IsVendor()
}

// IsStatusAnalyzed returns true if the summary analysis bit is set.
//
// This function checks whether bit 2 (Analyzed) is set, indicating that
// the summary analysis phase has completed for this module.
// It ensures thread-safe access through read-lock protection.
//
// Returns:
//   - bool: true if the Analyzed bit is set, false otherwise
func (o *mdl) IsStatusAnalyzed() bool {
	o.mx.RLock()
	defer o.mx.RUnlock()
	return o.sts.IsAnalyzed()
}

// IsStatusAudited1 returns true if the first audit report bit is set.
//
// This function checks whether bit 3 (Audited1) is set, indicating that
// the first audit report has been generated for this module.
// It ensures thread-safe access through read-lock protection.
//
// Returns:
//   - bool: true if the Audited1 bit is set, false otherwise
func (o *mdl) IsStatusAudited1() bool {
	o.mx.RLock()
	defer o.mx.RUnlock()
	return o.sts.IsAudited1()
}

// IsStatusAudited2 returns true if the second audit report bit is set.
//
// This function checks whether bit 4 (Audited2) is set, indicating that
// the second audit report has been generated for this module.
// It ensures thread-safe access through read-lock protection.
//
// Returns:
//   - bool: true if the Audited2 bit is set, false otherwise
func (o *mdl) IsStatusAudited2() bool {
	o.mx.RLock()
	defer o.mx.RUnlock()
	return o.sts.IsAudited2()
}

// IsStatusAudited3 returns true if the third audit report bit is set.
//
// This function checks whether bit 5 (Audited3) is set, indicating that
// the third audit report has been generated for this module.
// It ensures thread-safe access through read-lock protection.
//
// Returns:
//   - bool: true if the Audited3 bit is set, false otherwise
func (o *mdl) IsStatusAudited3() bool {
	o.mx.RLock()
	defer o.mx.RUnlock()
	return o.sts.IsAudited3()
}

// IsStatusAudited4 returns true if the fourth audit report bit is set.
//
// This function checks whether bit 6 (Audited4) is set, indicating that
// the fourth audit report has been generated for this module.
// It ensures thread-safe access through read-lock protection.
//
// Returns:
//   - bool: true if the Audited4 bit is set, false otherwise
func (o *mdl) IsStatusAudited4() bool {
	o.mx.RLock()
	defer o.mx.RUnlock()
	return o.sts.IsAudited4()
}

// IsStatusOutdated returns true if the out of date bit is set.
//
// This function checks whether bit 7 (Outdated) is set, indicating that
// this module has been flagged as out of date.
// It ensures thread-safe access through read-lock protection.
//
// Returns:
//   - bool: true if the Outdated bit is set, false otherwise
func (o *mdl) IsStatusOutdated() bool {
	o.mx.RLock()
	defer o.mx.RUnlock()
	return o.sts.IsOutdated()
}

// GetParentId returns the identifier of the parent of this module.
//
// A Go module is the root of its own hierarchy: it has no parent within the
// data model of the auditor. The method therefore always returns the zero
// identifier.
//
// Returns:
//   - audids.ID: the zero identifier, since a module has no parent.
func (o *mdl) GetParentId() audids.ID {
	return 0
}

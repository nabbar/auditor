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
	"path/filepath"

	audcol "github.com/nabbar/auditor/pkg/data/collection"
	audent "github.com/nabbar/auditor/pkg/data/entry"
	audids "github.com/nabbar/auditor/pkg/data/id"
	audmod "github.com/nabbar/auditor/pkg/data/mod"
	audpkg "github.com/nabbar/auditor/pkg/data/pkg"
	audsts "github.com/nabbar/auditor/pkg/data/status"
	auduxi "github.com/nabbar/auditor/pkg/uxi"
	semtps "github.com/nabbar/golib/semaphore/types"
)

// mdl represents the concrete implementation of the Manager interface.
//
// This struct holds the state of the manager, that is the user interface
// manager and the three collections of the data layer.
//
// The mdl struct is designed to be flexible and extensible, so that different
// implementations of the processing operations can be used interchangeably
// while the interface stays consistent.
//
// Key characteristics:
//   - It implements the Manager interface, and therefore the contract of the
//     user interface manager.
//   - It centralizes the management of the elements of the data layer: the
//     modules, the packages and the entries.
//   - It encapsulates the user interface manager, that is used for the user
//     interactions and the progress reporting.
//   - It uses the generic collections of the collection package, for a type
//     safe storage of the elements.
type mdl struct {
	// sem is the UI manager field (context and semaphore provider) that provides
	// context and semaphore functionality
	// for user interface interactions and concurrent operation management during AST processing.
	// This component handles user feedback, progress reporting, and synchronization mechanisms
	// that are essential for managing long-running AST operations.
	sem auduxi.Manager

	// mod represents a collection of module instances managed by this implementation.
	// Modules are top-level code units that contain multiple packages and represent complete
	// source code projects or libraries in the context of AST processing.
	mod audcol.Collection[audmod.Module]

	// pkg represents a collection of package instances managed by this implementation.
	// Packages are logical groupings of code elements within modules that organize related functionality.
	pkg audcol.Collection[audpkg.Package]

	// ent represents a collection of entry instances managed by this implementation.
	// Entries are individual code constructs such as functions, variables, or types within packages.
	ent audcol.Collection[audent.Entry]
}

// Close cleans up the manager state.
//
// This method implements the io.Closer interface, but does not close the embedded UI manager
// as it should be managed by the main UI manager to avoid resource conflicts. The cleanup
// performed by this method is minimal and focuses on any internal state management that
// might be required during the manager's lifecycle.
//
// This implementation ensures that resources are properly released while avoiding
// conflicts with external UI manager management. It provides a clean interface for
// terminating the manager's operations without interfering with the main application's
// user interface lifecycle.
//
// Returns:
//   - An error if cleanup operations fail, otherwise nil
func (o *mdl) Close() error {
	// closing ui manager must be in main ui manager not in usage
	return nil
}

// NewBar creates a new progress bar for tracking task completion.
//
// This method delegates to the embedded UI manager to provide visual feedback during AST processing.
// It allows for monitoring the progress of various operations such as parsing, analysis, or reporting,
// giving users a clear indication of how long tasks will take and their current status.
//
// The progress bar functionality is essential for providing user experience during intensive
// AST processing operations where users need visibility into operation completion percentages
// and estimated remaining time.
//
// Parameters:
//   - taskName: The name of the task for which the progress bar is created, used for labeling
//     and identification purposes in the user interface
//   - totalItems: The total number of items to be processed (used for calculating completion percentage)
//     This value determines the scale and accuracy of the progress tracking
//
// Returns:
//   - A semaphore progress bar instance that can be used to track task completion
//     and provide real-time feedback to users during processing
func (o *mdl) NewBar(taskName string, totalItems int) semtps.SemBar {
	return o.sem.NewBar(taskName, totalItems)
}

// NewDropBar creates a new progress bar for tracking task completion who's being dropped when completed.
//
// This method delegates to the embedded UI manager to provide visual feedback during AST processing.
// It allows for monitoring the progress of various operations such as parsing, analysis, or reporting,
// giving users a clear indication of how long tasks will take and their current status.
//
// The progress bar functionality is essential for providing user experience during intensive
// AST processing operations where users need visibility into operation completion percentages
// and estimated remaining time. The Drop version will remove the progress bar from UI when completed.
//
// Parameters:
//   - taskName: The name of the task for which the progress bar is created, used for labeling
//     and identification purposes in the user interface
//   - totalItems: The total number of items to be processed (used for calculating completion percentage)
//     This value determines the scale and accuracy of the progress tracking
//
// Returns:
//   - A semaphore progress bar instance that can be used to track task completion
//     and provide real-time feedback to users during processing
func (o *mdl) NewDropBar(taskName string, totalItems int) semtps.SemBar {
	return o.sem.NewDropBar(taskName, totalItems)
}

// FinishBar marks the given progress bars as finished and releases them.
func (o *mdl) FinishBar(bar ...semtps.SemBar) {
	o.sem.FinishBar(bar...)
}

// Clean removes all elements from the manager's collections.
//
// This method clears the entry, package, and module collections in that order,
// ensuring a complete reset of the manager's state. It is useful when the manager
// needs to be reused for a new parsing session or when all previously collected
// AST elements should be discarded.
func (o *mdl) Clean() {
	o.ent.Clean()
	o.pkg.Clean()
	o.mod.Clean()
}

// Merge combines the elements of another manager into this one.
//
// This method iterates over all modules, packages, and entries in the provided
// manager m and adds each element to the corresponding collection in this manager.
// The iteration order is: modules first, then packages, then entries.
//
// Parameters:
//   - m: The manager whose elements should be merged into this manager.
//     All modules, packages, and entries from m will be added to this manager's collections.
func (o *mdl) Merge(m Manager) {
	m.ModWalk(func(mod audmod.Module) bool {
		o.ModAdd(mod)
		return true
	})
	m.PkgWalk(func(pkg audpkg.Package) bool {
		o.PkgAdd(pkg)
		return true
	})
	m.EntWalk(func(ent audent.Entry) bool {
		o.EntAdd(ent)
		return true
	})
}

// SearchID computes the identifier of an element from path parts.
//
// The parts of the path are joined with the operating system path
// separator, and the resulting string is hashed by the audids.GenID
// helper. The returned identifier uniquely maps to the path and can be
// used to look up the corresponding element in the manager's
// collections.
//
// Parameters:
//   - s: The parts of the path of the element.
//
// Returns:
//   - audids.ID: The identifier of the element designated by the path.
func (o *mdl) SearchID(s ...string) audids.ID {
	return audids.GenID(filepath.Join(s...))
}

// SetStatusNone clears all the status bits of the element designated by the
// given identifier.
//
// The method looks up the module, the package, or the entry that the
// identifier designates, and clears every status bit, resetting the element
// to its initial unprocessed state.
//
// Parameters:
//   - id: The unique identifier of the element to update.
//
// Returns:
//   - None
func (o *mdl) SetStatusNone(id audids.ID) {
	o.setStatus(id, audsts.None, true)
}

// SetStatusParsed marks the AST parse phase as completed for the element
// designated by the given identifier.
//
// The method looks up the module, the package, or the entry that the
// identifier designates, and sets the status bit that indicates the AST
// parsing phase completed successfully.
//
// Parameters:
//   - id: The unique identifier of the element to update.
//
// Returns:
//   - None
func (o *mdl) SetStatusParsed(id audids.ID) {
	o.setStatus(id, audsts.Parsed, true)
}

// SetStatusVendor marks the AST vendor resolution phase as completed for the
// element designated by the given identifier.
//
// The method looks up the module, the package, or the entry that the
// identifier designates, and sets the status bit that indicates the AST
// vendor resolution phase completed successfully.
//
// Parameters:
//   - id: The unique identifier of the element to update.
//
// Returns:
//   - None
func (o *mdl) SetStatusVendor(id audids.ID) {
	o.setStatus(id, audsts.Vendor, true)
}

// SetStatusAnalyzed marks the summary analysis phase as completed for the
// element designated by the given identifier.
//
// The method looks up the module, the package, or the entry that the
// identifier designates, and sets the status bit that indicates the summary
// analysis phase completed successfully.
//
// Parameters:
//   - id: The unique identifier of the element to update.
//
// Returns:
//   - None
func (o *mdl) SetStatusAnalyzed(id audids.ID) {
	o.setStatus(id, audsts.Analyzed, true)
}

// SetStatusAudited1 marks the first audit report as generated for the element
// designated by the given identifier.
//
// The method looks up the module, the package, or the entry that the
// identifier designates, and sets the status bit that indicates the first audit
// report has been generated.
//
// Parameters:
//   - id: The unique identifier of the element to update.
//
// Returns:
//   - None
func (o *mdl) SetStatusAudited1(id audids.ID) {
	o.setStatus(id, audsts.Audited1, true)
}

// SetStatusAudited2 marks the second audit report as generated for the element
// designated by the given identifier.
//
// The method looks up the module, the package, or the entry that the
// identifier designates, and sets the status bit that indicates the second audit
// report has been generated.
//
// Parameters:
//   - id: The unique identifier of the element to update.
//
// Returns:
//   - None
func (o *mdl) SetStatusAudited2(id audids.ID) {
	o.setStatus(id, audsts.Audited2, true)
}

// SetStatusAudited3 marks the third audit report as generated for the element
// designated by the given identifier.
//
// The method looks up the module, the package, or the entry that the
// identifier designates, and sets the status bit that indicates the third audit
// report has been generated.
//
// Parameters:
//   - id: The unique identifier of the element to update.
//
// Returns:
//   - None
func (o *mdl) SetStatusAudited3(id audids.ID) {
	o.setStatus(id, audsts.Audited3, true)
}

// SetStatusAudited4 marks the fourth audit report as generated for the element
// designated by the given identifier.
//
// The method looks up the module, the package, or the entry that the
// identifier designates, and sets the status bit that indicates the fourth audit
// report has been generated.
//
// Parameters:
//   - id: The unique identifier of the element to update.
//
// Returns:
//   - None
func (o *mdl) SetStatusAudited4(id audids.ID) {
	o.setStatus(id, audsts.Audited4, true)
}

// SetStatusOutdated marks the element designated by the given identifier as
// out of date.
//
// The method looks up the module, the package, or the entry that the
// identifier designates, and sets the status bit that flags the element as out
// of date.
//
// Parameters:
//   - id: The unique identifier of the element to update.
//
// Returns:
//   - None
func (o *mdl) SetStatusOutdated(id audids.ID) {
	o.setStatus(id, audsts.Outdated, true)
}

// UnSetStatusParsed clears the AST parse phase status bit of the element
// designated by the given identifier.
//
// The method looks up the module, the package, or the entry that the
// identifier designates, and clears bit 0, which marks the AST parse phase.
//
// Parameters:
//   - id: The unique identifier of the element to update.
//
// Returns:
//   - None
func (o *mdl) UnSetStatusParsed(id audids.ID) {
	o.setStatus(id, audsts.Parsed, false)
}

// UnSetStatusVendor clears the AST vendor resolution phase status bit of the
// element designated by the given identifier.
//
// The method looks up the module, the package, or the entry that the
// identifier designates, and clears bit 1, which marks the AST vendor
// resolution phase.
//
// Parameters:
//   - id: The unique identifier of the element to update.
//
// Returns:
//   - None
func (o *mdl) UnSetStatusVendor(id audids.ID) {
	o.setStatus(id, audsts.Vendor, false)
}

// UnSetStatusAnalyzed clears the summary analysis phase status bit of the
// element designated by the given identifier.
//
// The method looks up the module, the package, or the entry that the
// identifier designates, and clears bit 2, which marks the summary analysis
// phase.
//
// Parameters:
//   - id: The unique identifier of the element to update.
//
// Returns:
//   - None
func (o *mdl) UnSetStatusAnalyzed(id audids.ID) {
	o.setStatus(id, audsts.Analyzed, false)
}

// UnSetStatusAudited1 clears the first audit report status bit of the element
// designated by the given identifier.
//
// The method looks up the module, the package, or the entry that the
// identifier designates, and clears bit 3, which marks the first audit
// report status.
//
// Parameters:
//   - id: The unique identifier of the element to update.
//
// Returns:
//   - None
func (o *mdl) UnSetStatusAudited1(id audids.ID) {
	o.setStatus(id, audsts.Audited1, false)
}

// UnSetStatusAudited2 clears the second audit report status bit of the element
// designated by the given identifier.
//
// The method looks up the module, the package, or the entry that the
// identifier designates, and clears bit 4, which marks the second audit
// report status.
//
// Parameters:
//   - id: The unique identifier of the element to update.
//
// Returns:
//   - None
func (o *mdl) UnSetStatusAudited2(id audids.ID) {
	o.setStatus(id, audsts.Audited2, false)
}

// UnSetStatusAudited3 clears the third audit report status bit of the element
// designated by the given identifier.
//
// The method looks up the module, the package, or the entry that the
// identifier designates, and clears bit 5, which marks the third audit
// report status.
//
// Parameters:
//   - id: The unique identifier of the element to update.
//
// Returns:
//   - None
func (o *mdl) UnSetStatusAudited3(id audids.ID) {
	o.setStatus(id, audsts.Audited3, false)
}

// UnSetStatusAudited4 clears the fourth audit report status bit of the element
// designated by the given identifier.
//
// The method looks up the module, the package, or the entry that the
// identifier designates, and clears bit 6, which marks the fourth audit
// report status.
//
// Parameters:
//   - id: The unique identifier of the element to update.
//
// Returns:
//   - None
func (o *mdl) UnSetStatusAudited4(id audids.ID) {
	o.setStatus(id, audsts.Audited4, false)
}

// UnSetStatusOutdated clears the out-of-date status bit of the element
// designated by the given identifier.
//
// The method looks up the module, the package, or the entry that the
// identifier designates, and clears bit 7, which marks the out-of-date flag.
//
// Parameters:
//   - id: The unique identifier of the element to update.
//
// Returns:
//   - None
func (o *mdl) UnSetStatusOutdated(id audids.ID) {
	o.setStatus(id, audsts.Outdated, false)
}

func (o *mdl) setStatus(id audids.ID, st audsts.Status, md bool) bool {
	var (
		fm func(id audids.ID) bool
		fp func(id audids.ID) bool
		fe func(id audids.ID) bool
	)

	switch st {
	case audsts.None:
		if md {
			fm = o.mod.SetStatusNone
			fp = o.pkg.SetStatusNone
			fe = o.ent.SetStatusNone
		}
	case audsts.Parsed:
		if md {
			fm = o.mod.SetStatusParsed
			fp = o.pkg.SetStatusParsed
			fe = o.ent.SetStatusParsed
		} else {
			fm = o.mod.UnSetStatusParsed
			fp = o.pkg.UnSetStatusParsed
			fe = o.ent.UnSetStatusParsed
		}
	case audsts.Vendor:
		if md {
			fm = o.mod.SetStatusVendor
			fp = o.pkg.SetStatusVendor
			fe = o.ent.SetStatusVendor
		} else {
			fm = o.mod.UnSetStatusVendor
			fp = o.pkg.UnSetStatusVendor
			fe = o.ent.UnSetStatusVendor
		}
	case audsts.Analyzed:
		if md {
			fm = o.mod.SetStatusAnalyzed
			fp = o.pkg.SetStatusAnalyzed
			fe = o.ent.SetStatusAnalyzed
		} else {
			fm = o.mod.UnSetStatusAnalyzed
			fp = o.pkg.UnSetStatusAnalyzed
			fe = o.ent.UnSetStatusAnalyzed
		}
	case audsts.Audited1:
		if md {
			fm = o.mod.SetStatusAudited1
			fp = o.pkg.SetStatusAudited1
			fe = o.ent.SetStatusAudited1
		} else {
			fm = o.mod.UnSetStatusAudited1
			fp = o.pkg.UnSetStatusAudited1
			fe = o.ent.UnSetStatusAudited1
		}
	case audsts.Audited2:
		if md {
			fm = o.mod.SetStatusAudited2
			fp = o.pkg.SetStatusAudited2
			fe = o.ent.SetStatusAudited2
		} else {
			fm = o.mod.UnSetStatusAudited2
			fp = o.pkg.UnSetStatusAudited2
			fe = o.ent.UnSetStatusAudited2
		}
	case audsts.Audited3:
		if md {
			fm = o.mod.SetStatusAudited3
			fp = o.pkg.SetStatusAudited3
			fe = o.ent.SetStatusAudited3
		} else {
			fm = o.mod.UnSetStatusAudited3
			fp = o.pkg.UnSetStatusAudited3
			fe = o.ent.UnSetStatusAudited3
		}
	case audsts.Audited4:
		if md {
			fm = o.mod.SetStatusAudited4
			fp = o.pkg.SetStatusAudited4
			fe = o.ent.SetStatusAudited4
		} else {
			fm = o.mod.UnSetStatusAudited4
			fp = o.pkg.UnSetStatusAudited4
			fe = o.ent.UnSetStatusAudited4
		}
	case audsts.Outdated:
		if md {
			fm = o.mod.SetStatusOutdated
			fp = o.pkg.SetStatusOutdated
			fe = o.ent.SetStatusOutdated
		} else {
			fm = o.mod.UnSetStatusOutdated
			fp = o.pkg.UnSetStatusOutdated
			fe = o.ent.UnSetStatusOutdated
		}
	}

	if fm != nil {
		if fm(id) {
			return true
		}
	}

	if fp != nil {
		if fp(id) {
			return true
		}
	}

	if fe != nil {
		if fe(id) {
			return true
		}
	}

	return false
}

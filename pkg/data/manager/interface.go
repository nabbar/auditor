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
	"encoding"
	"encoding/json"

	"github.com/fxamacker/cbor/v2"
	audcol "github.com/nabbar/auditor/pkg/data/collection"
	audent "github.com/nabbar/auditor/pkg/data/entry"
	audids "github.com/nabbar/auditor/pkg/data/id"
	audmod "github.com/nabbar/auditor/pkg/data/mod"
	audpkg "github.com/nabbar/auditor/pkg/data/pkg"
	audtps "github.com/nabbar/auditor/pkg/data/types"
	auduxi "github.com/nabbar/auditor/pkg/uxi"
)

// Manager is the interface that defines the data manager for the auditor.
//
// It provides access to the three collections of the data layer: modules,
// packages, and code entries. It exposes methods to create, retrieve, add,
// delete, and search the elements of these collections, and it delegates the
// status mutators to the element that the identifier designates.
//
// The Manager interface embeds the JSON and CBOR marshaler/unmarshaler
// interfaces, so that the manager can be serialized and deserialized in
// JSON and CBOR formats.
type Manager interface {
	json.Marshaler
	json.Unmarshaler
	cbor.Marshaler
	cbor.Unmarshaler
	encoding.BinaryMarshaler
	encoding.BinaryUnmarshaler

	// Manager provides the logging contract (Info, Warning,
	// Error, Fatal, and their Data and Stack variants), the progress bar
	// management, and the cancellation signal. The Manager delegates every
	// logging call to the embedded UI manager so that the messages of the
	// analysis layer and the messages of the user interface are rendered
	// through the same channel.
	auduxi.Manager

	// Clean removes all the elements of the three collections of the manager.
	//
	// The entries, the packages and the modules are removed, in that order.
	//
	// Returns:
	//   - None
	Clean()

	// Close cleans up the manager state.
	//
	// It implements the io.Closer interface, but does not close the embedded
	// UI manager (managed by the main UI manager to avoid resource conflicts).
	//
	// Returns:
	//   - An error if cleanup operations fail, otherwise nil
	Close() error

	// Merge combines the elements of another manager into this one.
	//
	// The modules, the packages and the entries of the other manager are added
	// to the corresponding collections of this manager.
	//
	// Parameters:
	//   - Manager: The manager whose elements have to be merged into this one.
	//
	// Returns:
	//   - None
	Merge(Manager)

	// SearchID computes the identifier of an element from its path.
	//
	// The parts of the path are joined with the path separator of the
	// operating system, and the result is hashed by the audids.GenID helper.
	//
	// Parameters:
	//   - ...string: The parts of the path of the element.
	//
	// Returns:
	//   - audids.ID: The identifier of the element designated by the path.
	SearchID(...string) audids.ID

	// ModNew creates a new Module with the specified path and file path.
	//
	// A module represents a complete source code unit that can contain multiple
	// packages. The path is the module path (for example
	// "github.com/example/project"), and the file path is the path of the
	// declaration file of the module.
	//
	// Parameters:
	//   - name: The path of the module.
	//   - path: The path of the file associated with the module.
	//
	// Returns:
	//   - audmod.Module: A newly created Module instance, or nil when the path
	//     of the module is invalid.
	ModNew(name string, path string) audmod.Module

	// ModNewOrMerge creates a new module, or merges it with an existing one when
	// it already exists.
	//
	// The new module is then stored in the collection: when a module with the
	// same identity already exists, the data of the new module is merged into
	// the existing one, so that no duplicate is created.
	//
	// Note:
	//   - The method returns the instance stored in the collection. When a merge
	//     occurred, the returned instance is the stored one that has been updated.
	//
	// Parameters:
	//   - name: The path of the module.
	//   - path: The path of the file associated with the module.
	//
	// Returns:
	//   - audmod.Module: The Module instance stored in the collection, or nil
	//     when the path of the module is invalid.
	ModNewOrMerge(name string, path string) audmod.Module

	// ModGet retrieves a module from the collection by its unique identifier.
	//
	// If no module with the specified ID exists, an empty instance created
	// by the constructor.
	//
	// Parameters:
	//   - id: The unique identifier of the module to retrieve.
	//
	// Returns:
	//   - audmod.Module: The Module instance if found, otherwise empty instance.
	ModGet(id audids.ID) audmod.Module

	// ModAdd stores a module in the collection for later retrieval and processing.
	//
	// If an instance with the same identity already exists and is not empty,
	// the new data is merged into the existing one when the merge succeeds,
	// or replaces it when the merge fails.
	//
	// Parameters:
	//   - mod: The Module instance to add to the collection.
	ModAdd(mod audmod.Module)

	// ModGetOrAdd retrieves an existing module or adds a new one if it doesn't
	// exist.
	//
	// The method first attempts to find a module matching the provided module's
	// identity. If found, it returns the existing module. If not found, it adds
	// the provided module to the collection and returns it.
	//
	// Parameters:
	//   - mod: The Module instance to retrieve or add.
	//
	// Returns:
	//   - audmod.Module: The existing or newly added Module instance.
	ModGetOrAdd(mod audmod.Module) audmod.Module

	// ModDel removes a module from the collection by its unique identifier.
	//
	// The deletion is cascaded: all packages that belong to the module are
	// removed first, which in turn cascades to the entries in those packages.
	// This prevents orphaned references.
	//
	// Parameters:
	//   - id: The unique identifier of the module to delete.
	ModDel(id audids.ID)

	// ModLen returns the number of modules currently stored in the collection.
	//
	// Returns:
	//   - int: The total number of modules in the collection.
	ModLen() int

	// ModWalk iterates over all modules in the collection using the provided
	// callback function.
	//
	// If the callback returns false, iteration stops early.
	//
	// Parameters:
	//   - fn: A callback function that receives a module and returns a boolean
	//     indicating whether to continue iteration (true) or stop (false).
	ModWalk(fn func(mod audmod.Module) bool)

	// ModKeys returns the identifiers of the modules of the collection.
	//
	// Returns:
	//   - []audids.ID: The identifiers of the stored modules.
	ModKeys() []audids.ID
	// ModList returns the paths of the modules of the collection.
	//
	// The modules are filtered on their vendor status, and the returned list
	// is sorted.
	//
	// Parameters:
	//   - vendor: true to list only the vendored modules, false to list only the non-vendored modules.
	//
	// Returns:
	//   - []string: The sorted paths of the matching modules.
	ModList(vendor bool) []string

	// PkgNew creates a new Package associated with the specified module and path.
	//
	// This method initializes a new package instance associated with a specific module.
	// Packages represent logical units within a module that contain related code elements.
	// They are typically created when parsing Go source files to organize code by package boundaries.
	//
	// Parameters:
	//   - mod: The module ID to associate with the new package
	//   - path: The file system path for the package, usually representing the package directory
	//
	// Returns:
	//   - A newly created Package instance that represents a logical grouping of code elements
	PkgNew(mod audids.ID, path string) audpkg.Package

	// PkgNewOrMerge creates a new Package or merges with an existing one if it
	// already exists.
	//
	// This method creates a new package with the given module ID and path, then
	// stores it in the collection. If a package with the same identity already
	// exists, the Store method merges the new data into the existing one.
	//
	// Note:
	//   - The method returns the instance stored in the collection, not the newly
	//     created package. When a merge occurred, the returned instance is the
	//     updated one from the collection.
	//
	// Parameters:
	//   - mod: The module ID to associate with the new package.
	//   - path: The file system path for the package.
	//
	// Returns:
	//   - The Package instance stored in the collection, or nil if the package
	//     could not be created.
	PkgNewOrMerge(mod audids.ID, path string) audpkg.Package

	// PkgGet retrieves a Package by its unique identifier.
	//
	// This method fetches an existing package from the collection using its unique identifier.
	// It allows for retrieving previously created packages when needed for further processing.
	// If no package with the specified ID exists, this method returns an empty instance
	// created by the constructor.
	//
	// Parameters:
	//   - id: The unique identifier of the package to retrieve
	//
	// Returns:
	//   - The Package instance if found, otherwise empty instance
	PkgGet(id audids.ID) audpkg.Package

	// PkgAdd stores a Package in the collection for later retrieval and processing.
	//
	// This method persists a package in the collection for use during AST parsing operations.
	// It is used to maintain state of packages that have been created during AST parsing.
	//
	// Parameters:
	//   - pkg: The Package instance to add to the collection
	PkgAdd(pkg audpkg.Package)

	// PkgGetOrAdd retrieves an existing Package or adds a new one if it doesn't exist.
	//
	// This method first attempts to find a package matching the provided package's identity.
	// If found, it returns the existing package. If not found, it adds the provided package
	// to the collection and returns it.
	//
	// Parameters:
	//   - pkg: The Package instance to retrieve or add
	//
	// Returns:
	//   - The existing or newly added Package instance
	PkgGetOrAdd(pkg audpkg.Package) audpkg.Package

	// PkgDel removes a Package from the collection by its unique identifier.
	//
	// This method deletes a package from the collection using its unique identifier.
	// It is typically called when cleaning up or removing packages that are no longer needed,
	// such as during resource cleanup or when processing changes in source code structure.
	//
	// Parameters:
	//   - id: The unique identifier of the package to delete
	PkgDel(id audids.ID)

	// PkgLen returns the number of packages currently stored in the collection.
	//
	// This method provides a count of all packages managed by this manager instance,
	// which can be useful for monitoring or debugging purposes.
	//
	// Returns:
	//   - The total number of packages in the collection
	PkgLen() int

	// PkgWalk iterates over all packages in the collection using the provided callback function.
	//
	// This method executes a callback function for each package in the collection,
	// allowing for processing or analysis of all stored packages.
	// If the callback returns false, iteration stops early.
	//
	// Parameters:
	//   - fn: A callback function that receives a package and returns a boolean indicating
	//     whether to continue iteration (true) or stop (false)
	PkgWalk(fn func(pkg audpkg.Package) bool)

	// PkgSearch performs an exact match search for a package by its import path.
	//
	// This method searches for a package that exactly matches the given import path.
	// It is useful when looking for a specific package by its precise import path,
	// such as during import resolution or dependency analysis.
	//
	// Parameters:
	//   - path: The full import path to search for (e.g., "github.com/example/project/pkg")
	//
	// Returns:
	//   - The Package instance if found, otherwise an empty instance created by the constructor (never nil; test IsEmpty)
	PkgSearch(path string) audpkg.Package

	// PkgSearchLike performs a partial match search for the packages by their
	// import path.
	//
	// This method searches for the packages whose full path is contained in the
	// given search string. It returns the package with the longest matching
	// path, which is particularly useful when dealing with the partial or the
	// ambiguous package references, such as during the resolution or the
	// completion of a package name.
	//
	// Note:
	//   - The containment is tested in that direction: the full path of the
	//     package has to be a part of the search string.
	//
	// Parameters:
	//   - path: The partial import path to search for, for example
	//     "example/project/pkg".
	//
	// Returns:
	//   - audpkg.Package: The Package instance if found, otherwise an empty instance created by the constructor (never nil; test IsEmpty).
	PkgSearchLike(path string) audpkg.Package

	// PkgKeys returns the identifiers of the packages of the collection.
	//
	// Returns:
	//   - []audids.ID: The identifiers of the stored packages.
	PkgKeys() []audids.ID

	// PkgModIds returns the identifiers of the modules that contain the
	// packages of the collection.
	//
	// The packages are filtered on their vendor status, and the duplicate
	// identifiers are removed.
	//
	// Parameters:
	//   - vendor: true to list only the vendored modules id, false to
	//     list only the non-vendored modules id.
	//
	// Returns:
	//   - []audids.ID: The identifiers of the modules that hold the matching
	//     packages.
	PkgModIds(vendor bool) []audids.ID

	// PkgList returns the full paths of the packages of the collection.
	//
	// The packages are filtered on the identifier of their module, and the
	// returned list is sorted.
	//
	// Parameters:
	//   - mod: The identifier of the module that has to be taken into account.
	//     The zero identifier matches every module.
	//
	// Returns:
	//   - []string: The sorted full paths of the matching packages.
	PkgList(mod audids.ID) []string

	// EntNew creates a new Entry for the given package using the specified parameters.
	//
	// An entry represents an individual code construct within a package, such as a
	// function, a variable, or a type. The entry is created from the package
	// identifier, the source element name, its type, the code type identifier,
	// the language identifier, and the raw source content.
	//
	// Parameters:
	//   - pkg: The identifier of the package that contains the entry.
	//   - name: The name of the source element (for example, a function name or
	//     a variable name).
	//   - typ: The type of the source element (for example, "func", "var", or
	//     "type").
	//   - codeType: The code type identifier that defines the category of the
	//     code element.
	//   - lang: The language identifier for the source content.
	//   - src: The raw source content as a byte slice.
	//
	// Returns:
	//   - audent.Entry: The newly created Entry instance, or nil when the
	//     parameters are invalid.
	EntNew(pkg audids.ID, name string, typ string, codeType audtps.CodeType, lang string, src []byte) audent.Entry

	// EntNewOrMerge creates a new entry or, if an entry with the same key already
	// exists, returns the existing entry without creating a duplicate.
	//
	// This method is useful when you want to ensure that each code element is
	// represented by exactly one entry instance. The instance is created and
	// stored: when an entry with the same identity already exists, the new
	// data is merged into the stored one (or replaces it if the merge fails).
	// The method returns the stored instance (the result of Load on the
	// stored identity), never the transient newly-created one.
	//
	// Parameters:
	//   - pkg: The identifier of the package that contains the entry.
	//   - name: The name of the source element.
	//   - typ: The type of the source element.
	//   - codeType: The code type identifier.
	//   - lang: The language identifier.
	//   - src: The raw source content as a byte slice.
	//
	// Returns:
	//   - audent.Entry: The existing entry if one with the same key exists, or a
	//     newly created entry. If the parameters are invalid, nil is returned.
	//
	// Note:
	//   When an entry with the same key already exists, the new data is merged
	//   into the stored instance (or replaces it if the merge fails). The
	//   method returns the stored instance, never the transient newly-created
	//   one.
	EntNewOrMerge(pkg audids.ID, name string, typ string, codeType audtps.CodeType, lang string, src []byte) audent.Entry

	// EntGet retrieves an Entry by its unique identifier.
	//
	// This method looks up an entry in the collection by its identifier. If the
	// entry exists, it is returned; otherwise, an empty instance created by the
	// constructor when the identifier is unknown.
	//
	// Parameters:
	//   - id: The unique identifier of the entry to retrieve.
	//
	// Returns:
	//   - audent.Entry: The Entry instance if found, or empty instance if no
	//     entry with the given identifier exists.
	EntGet(id audids.ID) audent.Entry

	// EntAdd stores an Entry in the collection for later retrieval and processing.
	//
	// If an entry with the same key already exists, the existing entry is updated
	// with the data from the provided entry.
	//
	// Parameters:
	//   - ent: The Entry instance to add to the collection.
	EntAdd(ent audent.Entry)

	// EntGetOrAdd retrieves an existing Entry or adds a new one if it does not exist.
	//
	// This method first attempts to find an entry matching the provided entry's key.
	// If found, it returns the existing entry. If not found, it adds the provided
	// entry to the collection and returns it.
	//
	// Parameters:
	//   - ent: The Entry instance to retrieve or add.
	//
	// Returns:
	//   - audent.Entry: The existing or newly added Entry instance.
	EntGetOrAdd(ent audent.Entry) audent.Entry

	// EntDel removes an Entry from the collection by its unique identifier.
	//
	// If the entry does not exist, this method has no effect.
	//
	// Parameters:
	//   - id: The unique identifier of the entry to delete.
	EntDel(id audids.ID)

	// EntLen returns the number of entries currently stored in the collection.
	//
	// Returns:
	//   - int: The total number of entries in the collection.
	EntLen() int

	// EntWalk iterates over all entries in the collection using the provided callback
	// function.
	//
	// If the callback returns false, iteration stops early.
	//
	// Parameters:
	//   - fn: A callback function that receives an entry and returns a boolean
	//     indicating whether to continue iteration (true) or stop (false).
	EntWalk(fn func(ent audent.Entry) bool)

	// EntKeys returns the identifiers of the entries of the collection.
	//
	// Returns:
	//   - []audids.ID: The identifiers of the stored entries.
	EntKeys() []audids.ID

	// EntPkgIds returns the identifiers of the packages that contain the
	// entries of the collection.
	//
	// The entries are filtered on their vendor status, and the duplicate
	// identifiers are removed.
	//
	// Parameters:
	//   - vendor: true to list only the vendored packages id, false to
	//     list only the non-vendored packages id.
	//
	// Returns:
	//   - []audids.ID: The identifiers of the packages that hold the matching
	//     entries.
	EntPkgIds(vendor bool) []audids.ID

	// EntDepPkgIds returns the identifiers of the packages that hold the
	// dependencies of the entries of the collection.
	//
	// The entries are filtered on their vendor status, the dependencies are
	// resolved on demand, and the duplicate identifiers are removed.
	//
	// Parameters:
	//   - vendor: true to list only the vendored packages id, false to
	//     list only the non-vendored packages id.
	//
	// Returns:
	//   - []audids.ID: The identifiers of the packages that hold the
	//     dependencies of the matching entries.
	EntDepPkgIds(vendor bool) []audids.ID

	// EntList returns the full paths of the entries of the collection.
	//
	// The entries are filtered on the identifier of their package, and the
	// returned list is sorted.
	//
	// Parameters:
	//   - pkg: The identifier of the package that has to be taken into account.
	//     The zero identifier matches every package.
	//
	// Returns:
	//   - []string: The sorted full paths of the matching entries.
	EntList(pkg audids.ID) []string

	// SetStatusNone clears all status bits for the model instance.
	//
	// This method resets the status to the default "None" state where no
	// processing phase is active. After this call, all other status bits
	// are cleared and the instance returns to its initial state.
	SetStatusNone(audids.ID)

	// SetStatusParsed marks the AST parse phase as completed.
	//
	// This method sets bit 0 to indicate that the AST parsing phase has
	// successfully completed for the model instance.
	SetStatusParsed(audids.ID)

	// SetStatusVendor marks the AST vendor resolution phase as completed.
	//
	// This method sets bit 1 to indicate that the AST vendor resolution
	// phase has successfully completed for the model instance.
	SetStatusVendor(audids.ID)

	// SetStatusAnalyzed marks the summary analysis phase as completed.
	//
	// This method sets bit 2 to indicate that the summary analysis phase
	// has successfully completed for the model instance.
	SetStatusAnalyzed(audids.ID)

	// SetStatusAudited1 marks the first audit report as generated.
	//
	// This method sets bit 3 to indicate that the first audit report
	// has been generated for the model instance.
	SetStatusAudited1(audids.ID)

	// SetStatusAudited2 marks the second audit report as generated.
	//
	// This method sets bit 4 to indicate that the second audit report
	// has been generated for the model instance.
	SetStatusAudited2(audids.ID)

	// SetStatusAudited3 marks the third audit report as generated.
	//
	// This method sets bit 5 to indicate that the third audit report
	// has been generated for the model instance.
	SetStatusAudited3(audids.ID)

	// SetStatusAudited4 marks the fourth audit report as generated.
	//
	// This method sets bit 6 to indicate that the fourth audit report
	// has been generated for the model instance.
	SetStatusAudited4(audids.ID)

	// SetStatusOutdated marks the element designated by the given identifier
	// as out of date.
	//
	// This method sets bit 7 to indicate that the model instance has
	// been flagged as out of date.
	SetStatusOutdated(audids.ID)

	// UnSetStatusParsed clears the AST parse phase status bit.
	//
	// This method clears bit 0 from the model instance status, removing
	// the indication that AST parsing has completed. Other status bits
	// remain unchanged.
	UnSetStatusParsed(audids.ID)

	// UnSetStatusVendor clears the AST vendor resolution phase status bit.
	//
	// This method clears bit 1 from the model instance status, removing
	// the indication that vendor resolution has completed. Other status
	// bits remain unchanged.
	UnSetStatusVendor(audids.ID)

	// UnSetStatusAnalyzed clears the summary analysis phase status bit.
	//
	// This method clears bit 2 from the model instance status, removing
	// the indication that summary analysis has completed. Other status
	// bits remain unchanged.
	UnSetStatusAnalyzed(audids.ID)

	// UnSetStatusAudited1 clears the first audit report status bit.
	//
	// This method clears bit 3 from the model instance status, removing
	// the indication that the first audit report was generated. Other
	// status bits remain unchanged.
	UnSetStatusAudited1(audids.ID)

	// UnSetStatusAudited2 clears the second audit report status bit.
	//
	// This method clears bit 4 from the model instance status, removing
	// the indication that the second audit report was generated. Other
	// status bits remain unchanged.
	UnSetStatusAudited2(audids.ID)

	// UnSetStatusAudited3 clears the third audit report status bit.
	//
	// This method clears bit 5 from the model instance status, removing
	// the indication that the third audit report was generated. Other
	// status bits remain unchanged.
	UnSetStatusAudited3(audids.ID)

	// UnSetStatusAudited4 clears the fourth audit report status bit.
	//
	// This method clears bit 6 from the model instance status, removing
	// the indication that the fourth audit report was generated. Other
	// status bits remain unchanged.
	UnSetStatusAudited4(audids.ID)

	// UnSetStatusOutdated clears the out of date status bit.
	//
	// This method clears bit 7 from the model instance status, removing
	// the out of date flag. Other status bits remain unchanged.
	UnSetStatusOutdated(audids.ID)
}

// New creates and returns a new Manager instance along with its Linker.
//
// This function initializes a manager with the provided user interface
// manager, and with the default implementations of the operations. It sets up
// the internal structure that manages the elements of the data layer, with the
// default callback functions.
//
// The returned Manager instance provides the management capabilities, and the
// returned Linker provides the same capabilities as function pointers, so that
// they can be injected into the other components of the application.
//
// Parameters:
//   - uim: The user interface manager to use for the user interactions, that
//     provides the context of the user facing operations and of the feedback
//     during the processing.
//
// Returns:
//   - Manager: A new Manager instance, ready to be used.
//   - *Linker: A new Linker instance, whose function pointers all reference
//     the methods of the manager.
func New(uim auduxi.Manager) (Manager, *Linker) {
	m := &mdl{
		sem: uim,
		mod: audcol.New[audmod.Module](audmod.Empty),
		pkg: audcol.New[audpkg.Package](audpkg.Empty),
		ent: audcol.New[audent.Entry](audent.Empty),
	}

	return newLinker(m)
}

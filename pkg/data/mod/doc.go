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

// Package mod provides the data model of Go modules tracked by the auditor.
//
// # Module
//
// The public interface of the package is Module, which embeds the generic
// auddat.Data[Module] contract. That contract provides identity management
// through a unique audids.ID, lifecycle status tracking as a bit field
// (see the status sub-package), summary text, and keyed audit report handling.
// On top of these shared facilities, the Module interface adds accessors and
// mutators specific to a Go module.
//
// A Module instance holds:
//
//   - The canonical module path (e.g. "github.com/user/repo").
//   - The local file path of the associated go.mod file or a .go source file.
//   - The lifecycle status as a bit field with eight phases.
//   - A brief summary description of the module.
//   - A collection of audit reports keyed by name.
//   - A list of programming language identifiers associated with the module.
//
// The vendor status is not stored as a field. It is computed on demand by the
// IsVendor method, which returns true when the file path is empty. This keeps
// the model lightweight and avoids stale state after the file path is updated
// via SetFile.
//
// # Construction
//
// Modules are created through two exported constructors:
//
//   - New(mod, file string) Module: builds a Module from a module path and
//     an associated file path. The module path is normalized by CleanPath;
//     if the resulting path is empty, New returns nil. The ID is derived from
//     the cleaned module path via audids.GenID. The status is initialized to
//     audsts.None, the summary is empty, the report map is nil, and the
//     language list is nil.
//   - Empty() Module: builds an uninitialized Module with zero fields. This is
//     useful as a placeholder or as a sentinel value when no concrete module
//     information is available.
//
// A FuncMod is exported as a constructor function type (func() Module). It can
// be used in factory patterns to decouple callers from the concrete Module
// implementation.
//
// # Data contract methods (from auddat.Data[Module])
//
// Every Module instance provides the following methods inherited from the
// generic Data[M] contract, which is shared by all auditor models (modules,
// packages, and code entries):
//
//   - GetID(): returns the unique identifier derived at construction; it is
//     constant except when overwritten by unmarshaling (the unmarshalers
//     restore the stored identifier).
//   - GetParentId(): returns the zero identifier since a Go module has no
//     parent in the data model.
//   - IsEmpty(): reports whether the module carries enough data to be
//     processed. It checks the ID, the module path, and the file path. A
//     non-vendored module with no file path is considered empty.
//   - IsEqual(M): performs a deep content comparison with another Module.
//     Two modules are equal when they share the same ID, module path, file
//     path, and vendor status. Both must be non-empty.
//   - Merge(any): folds the data of another compatible Module into this
//     instance. The merge requires that both modules share the same ID and
//     the same module path. It updates the file path (if the source has a
//     non-empty path that differs), the summary (if the source has a
//     non-empty summary that differs), the status (via bitwise OR if the
//     source status is not audsts.None and differs), all non-empty reports
//     from the source (overwriting existing reports with the same name),
//     and appends languages from the source that are not already present.
//     Returns true on success, false if the type assertion fails or if the
//     ID/module path do not match.
//
// # Lifecycle status
//
// The status is a bit field with eight independent bits that track the
// completion of processing phases:
//
//   Bit 0 - Parsed:  the AST parsing phase has completed.
//   Bit 1 - Vendor:  the AST vendor resolution phase has completed.
//   Bit 2 - Analyzed: the summary analysis phase has completed.
//   Bit 3 - Audited1: the first audit report has been generated.
//   Bit 4 - Audited2: the second audit report has been generated.
//   Bit 5 - Audited3: the third audit report has been generated.
//   Bit 6 - Audited4: the fourth audit report has been generated.
//   Bit 7 - Outdated: the module has been flagged as out of date.
//
// Each bit can be set with a SetStatus{Phase}() method, cleared with an
// UnSetStatus{Phase}() method, or checked with an IsStatus{Phase}() method.
// Each of these methods delegates to the corresponding method on the
// audsts.Status type (e.g. SetParsed, UnSetParsed, IsParsed). The
// SetStatusNone() method clears all bits at once. The generic SetStatus()
// method replaces the entire bit field; the dedicated phase methods are
// preferred because they update a single phase while leaving the others
// untouched.
//
// # Language management
//
// Modules track a list of programming language identifiers associated with
// the module. Three methods manage this list:
//
//   - GetLang() []string: returns a copy of the internal language list.
//   - SetLang(l []string): replaces the entire language list. The supplied
//     slice is copied, so subsequent mutations of the caller's slice do not
//     affect the module.
//   - AddLang(l ...string): appends one or more language identifiers to the
//     list, skipping any that are already present.
//
// # Package path resolution
//
// GetPkg(path string) resolves a file path against the module and returns the
// package directory, the base file name, and a validity flag. The path is
// first normalized by CleanPath; when the resulting path does not start with
// the module's path, the path is considered outside the module and a zero
// result is reported. Otherwise, the module-prefix is stripped and the
// remainder is returned as the package directory.
//
// The package also exports two standalone helper functions:
//
//   - HasModule(mod, pth string) bool: reports whether the given path is
//     inside the given module. Both paths are normalized by CleanPath before
//     comparison. Returns true when the paths are equal or when the supplied
//     path starts with the module path followed by a '/' separator.
//   - GetPackage(mod, pth string) (string, string, bool): resolves a path
//     against a module without requiring a Module instance. Both paths are
//     normalized by CleanPath. Returns the package directory, the file name,
//     and a validity flag. If either path is empty after normalization, or if
//     the path is not inside the module (as determined by HasModule), the
//     function returns an invalid result.
//
// # Serialization
//
// Modules support serialization and deserialization in two formats: JSON and
// CBOR. The Module interface embeds the corresponding marshaler and
// unmarshaler contracts (json.Marshaler, json.Unmarshaler, cbor.Marshaler,
// cbor.Unmarshaler). BinaryMarshaler and BinaryUnmarshaler are also
// implemented by delegating to the CBOR format, providing a compact binary
// representation.
//
// All serialization methods share a common Export struct that holds the
// complete representation of the module data, ensuring consistency across
// formats. The Export struct contains the ID (Id), module path (Mod), file
// path (File), lifecycle status (Status), summary (Sum), the keyed map of
// audit reports (Rep), and the language list (Lang).
//
// Marshal operations read the module fields under a read lock and copy them
// into an Export value, then encode that value outside the lock. The function
// marshallObj acquires a shared read lock and builds a detached snapshot
// (fields copied by value, maps rebuilt) before encoding; the returned bytes
// cannot be affected by later modifications of the model.
//
// Unmarshal operations apply the deserialized data to the current module
// instance under a write lock, making them thread-safe.
//
// # Helpers
//
// The following helpers are exported:
//
//   - New(mod, file string) Module: builds a Module from a module path and
//     a file path. See Construction above.
//   - Empty() Module: builds an uninitialized Module. See Construction above.
//   - CleanPath(path string) (string, string): normalizes a file path into
//     its directory and file name components, validating that the file has a
//     ".go" extension or is named "go.mod". It also strips leading "/" or "."
//     prefixes and trailing "/" suffixes from the directory path.
//   - HasModule(mod, pth string) bool: checks whether a path is inside a
//     module. See Package path resolution above.
//   - GetPackage(mod, pth string) (string, string, bool): resolves a path
//     against a module without a Module instance. See Package path resolution
//     above.
//
// # Thread safety
//
// All state mutations in a Module are guarded by an internal read-write mutex
// (sync.RWMutex). Write operations (SetMod, SetFile, SetLang, SetStatus,
// SetSummary, SetReports, DelReports, AddLang, and all
// SetStatus{Phase}/UnSetStatus{Phase} methods) acquire an exclusive lock.
// Read operations (GetMod, GetFile, GetLang, GetPkg, IsVendor, GetStatus,
// GetSummary, GetReports, LstReports, GetParentId, and all
// IsStatus{Phase} methods) acquire a shared lock. Merge acquires an exclusive
// lock for the entire duration of the update. This makes Module instances
// safe for concurrent access.
//
// # Data flow
//
// The module data follows this processing pipeline:
//
//   Discovery          -> New(mod, file) creates the Module with status None
//           |
//   AST Parsing        -> Parsed bit set after the module is scanned
//           |
//   Vendor Resolution  -> Vendor bit set after vendor status is resolved
//           |
//   Summary Analysis   -> Analyzed bit set after a summary is computed
//           |
//   Audit              -> Audited1/2/3/4 bits set as each report is generated
//           |
//   Reporting          -> Reports are stored in the module's keyed map
//
// The status allows the auditor to resume an interrupted analysis: it can
// inspect each bit to determine which phase remains to be completed.
//
//   Data sources                              Module state
//   ---------------                           --------------
//   module path ----------------------> mod   (canonical path, cleaned on New)
//   file path ------------------------> fgm   (local file path, no validation)
//   mod ------------------------------>  id   (deterministic, derived by GenID)
//   processing -----------------------> sts   (8-bit status field)
//   analysis -------------------------> sum   (summary text)
//   audit  ---------------------------> rep   (keyed map of audrep.Report)
//   languages ------------------------> lng   (list of language identifiers)

package mod

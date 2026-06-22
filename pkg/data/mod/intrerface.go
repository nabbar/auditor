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
	"encoding"
	"encoding/json"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/fxamacker/cbor/v2"
	auddat "github.com/nabbar/auditor/pkg/data"
	audids "github.com/nabbar/auditor/pkg/data/id"
	audsts "github.com/nabbar/auditor/pkg/data/status"
)

// FuncMod is a constructor function type that returns a new Module instance.
//
// It is used in factory patterns to decouple callers from the concrete Module
// implementation. A FuncMod value is invoked with no arguments and yields a
// fully initialized Module.
//
// Example:
//
//	var factory mod.FuncMod = func() mod.Module {
//	    return mod.New("example.com/repo", "/path/to/file.go")
//	}
//	m := factory()
type FuncMod func() Module

// Module is the interface describing a Go module tracked by the auditor.
//
// A Module embeds the generic auddat.Data[Module] interface, which provides
// identity, status, summary, and report management, and adds module-specific
// accessors and mutators. It also embeds the standard marshaler/unmarshaler
// interfaces for JSON, CBOR, and the encoding.BinaryMarshaler/Unmarshaler
// interfaces so that Module values can be serialized in any of those formats.
//
// Implementations must be safe for concurrent use: all state reads and writes
// are protected by an internal read-write mutex.
type Module interface {
	json.Marshaler
	json.Unmarshaler
	cbor.Marshaler
	cbor.Unmarshaler
	encoding.BinaryMarshaler
	encoding.BinaryUnmarshaler

	// Data [Module] provides the common data-management contract:
	// unique identifier, lifecycle status, summary, and report
	// accessors shared by all auditor data types.
	auddat.Data[Module]

	// GetMod returns the canonical module path.
	//
	// The returned string is the path of the module, for example
	// "github.com/user/repo". It is the path that has been supplied to the
	// constructor New, where it has been normalized by CleanPath, or the path
	// that has been supplied to SetMod, which stores it as it is.
	//
	// Returns:
	//   - string: The path of the module.
	GetMod() string

	// GetPkg resolves a path against this module and returns the directory of
	// the package, the name of the file and a validity flag.
	//
	// The path is first normalized by CleanPath. When the resulting directory
	// does not start with the path of the module, the path is considered
	// outside the module and the function reports an invalid result.
	// Otherwise, the prefix of the module is stripped and the remainder is
	// returned as the directory of the package.
	//
	// Parameters:
	//   - path: a path to resolve against the module, for example
	//     "subdir/file.go".
	//
	// Returns:
	//   - pkg: the directory of the package derived from path, for example
	//     "subdir", or an empty string when the path is invalid.
	//   - file: the file name derived from path, for example
	//     "file.go", or an empty string when the file is not a Go source file
	//     and is not the go.mod file.
	//   - valid: true when the path has been resolved inside the module, false
	//     otherwise.
	GetPkg(string) (pkg string, mod string, valid bool)

	// GetFile returns the full path of the Go source file associated with
	// this module.
	//
	// The path identifies the specific .go file (or go.mod) that this Module
	// value was created from. An empty string indicates that no file is
	// associated (see Empty).
	GetFile() string

	// IsVendor reports whether this module is a vendored dependency.
	//
	// A module is considered vendored when it has no associated file path
	// (the file path is empty). Vendored modules are the third-party
	// dependencies managed by the vendor mechanism of Go, and they may be
	// treated differently from the direct dependencies during the analysis.
	//
	// Returns:
	//   - bool: true when the module is vendored, false otherwise.
	IsVendor() bool

	// SetMod updates the module path.
	//
	// The supplied path is stored as it is: it is not normalized by CleanPath.
	// The caller is expected to provide an already normalized path. The
	// operation is thread-safe.
	//
	// Parameters:
	//   - mod: the new module path to store.
	SetMod(string)

	// SetFile updates the path of the file associated with this module.
	//
	// The supplied path is stored as it is, and it is not validated by
	// CleanPath. The vendor status of the module is not stored either: it is
	// computed by IsVendor from the path of the file. The operation is
	// thread-safe.
	//
	// Parameters:
	//   - file: the new file path to store.
	SetFile(string)

	// GetLang returns the list of programming languages associated with this
	// module.
	//
	// Returns:
	//   - []string: a slice of language identifiers associated with this module.
	GetLang() []string

	// SetLang replaces the list of programming languages associated with this
	// module.
	//
	// The supplied slice is copied into the module's internal storage, so
	// subsequent mutations of the caller's slice do not affect the module.
	//
	// Parameters:
	//   - l: the new list of language identifiers to associate with this module.
	SetLang(l []string)

	// AddLang appends the given language identifiers to this module's language
	// list, skipping any that are already present.
	//
	// Duplicate entries are silently ignored.
	//
	// Parameters:
	//   - l: one or more language identifiers to add.
	AddLang(l ...string)
}

// New constructs a Module from a module path and an associated file path.
//
// The module path is normalized by CleanPath. When the resulting path is
// empty, New returns nil.
//
// The returned Module is initialized with:
//   - id:  a unique identifier derived from the cleaned module path via
//     audids.GenID.
//   - mod: the cleaned module path.
//   - fgm: the file path as it has been supplied, without any validation.
//   - sts: audsts.None, indicating that the module has not been processed
//     yet.
//   - sum: an empty summary string.
//   - rep: a nil map of reports.
//
// The vendor status of the module is not stored: it is computed by IsVendor
// from the path of the file.
//
// Parameters:
//   - mod:  the module path (directory structure).
//   - file: the file path associated with this module.
//
// Returns:
//   - Module: A new Module instance, or nil when the module path is invalid
//     or empty.
func New(mod, file string) Module {
	if mod, _ = CleanPath(mod); len(mod) < 1 {
		return nil
	}

	return &mdl{
		mx:  sync.RWMutex{},
		id:  audids.GenID(mod),
		mod: mod,
		fgm: file,
		sts: audsts.None,
		sum: "",
		rep: nil,
	}
}

// CleanPath normalizes a file path into its directory and its file name
// components.
//
// The function performs the following steps:
//  1. Replaces any OS-specific path separator with "/" to ensure a
//     consistent representation across platforms.
//  2. Extracts the base file name using filepath.Base.
//  3. Validates the file name: it must have a ".go" extension (case-insensitive)
//     or be exactly "go.mod" (case-insensitive). If neither condition holds,
//     the returned file name is "" and the directory path is not extracted.
//  4. Normalizes the directory path with a single path.Clean pass, then trims
//     the leading and trailing "/" characters. A leading ".." prefix is
//     preserved (for example "../pkg/file.go" yields the directory "../pkg");
//     "." and ".." alone yield an empty directory.
//
// Parameters:
//   - path: the raw file path to normalize.
//
// Returns:
//   - string: the cleaned directory path.
//   - string: the validated base file name, or "" when the extension is not
//     ".go" and the name is not "go.mod".
func CleanPath(p string) (string, string) {
	if s := string(filepath.Separator); s != "/" {
		p = strings.ReplaceAll(p, s, "/")
	}

	var f = filepath.Base(p)

	if strings.ToLower(filepath.Ext(f)) != ".go" && strings.ToLower(f) != "go.mod" {
		f = ""
	} else {
		p = filepath.Dir(p)
	}

	p = strings.Trim(path.Clean(p), "/")

	switch p {
	case "":
		return "", f
	case ".", "..":
		return "", f
	default:
		return p, f
	}
}

// HasModule reports whether the given path is inside the given module.
//
// Both the module path and the supplied path are normalized by CleanPath
// before the comparison. If the module path is empty after normalization,
// the function returns false. The function returns true when the paths are
// equal, or when the supplied path starts with the module path followed
// by a '/' separator.
//
// Parameters:
//   - mod: the module path to check against.
//   - pth: the path to test for containment within the module.
//
// Returns:
//   - bool: true when pth is inside or equal to the module, false otherwise.
func HasModule(mod, pth string) bool {
	mod, _ = CleanPath(mod)
	pth, _ = CleanPath(pth)

	if len(mod) < 1 {
		return false
	}

	if mod == pth {
		return true
	}

	return strings.HasPrefix(pth, mod) && pth[len(mod)] == '/'
}

// GetPackage resolves a path against a module and returns the directory of
// the package, the name of the file, and a validity flag.
//
// Both the module path and the supplied path are normalized by CleanPath.
// If either is empty after normalization, or if the path is not inside the
// module (as determined by HasModule), the function returns an invalid result.
// When the path equals the module path, the package directory is empty and
// the file name is the base name of the file. Otherwise, the package directory
// is the remainder of the path after stripping the module prefix.
//
// Parameters:
//   - mod: the module path to resolve against.
//   - pth: the path to resolve.
//
// Returns:
//   - string: the directory of the package, or an empty string if invalid.
//   - string: the base name of the file, or an empty string if invalid.
//   - bool: true when the path was resolved successfully, false otherwise.
func GetPackage(mod, pth string) (string, string, bool) {
	var f string

	pth, f = CleanPath(pth)
	mod, _ = CleanPath(mod)

	if mod == "" || pth == "" {
		return "", "", false
	}

	if !HasModule(mod, pth) {
		return "", "", false
	}

	if pth == mod {
		return "", f, true
	}

	return pth[len(mod)+1:], f, true
}

// Empty returns a zero-value Module with no associated module path or file.
//
// The returned Module is initialized with:
//   - id:  0, no identifier assigned.
//   - mod: "", an empty module path.
//   - fgm: "", no file associated.
//   - sts: audsts.None, indicating that the module is in an undefined or
//     unprocessed state.
//   - sum: "", an empty summary string.
//   - rep: nil, no report.
//
// This is useful as a placeholder or as a sentinel value when no concrete
// module information is available.
func Empty() Module {
	return &mdl{
		mx:  sync.RWMutex{},
		id:  0,
		mod: "",
		fgm: "",
		sts: audsts.None,
		sum: "",
		rep: nil,
	}
}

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
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	audids "github.com/nabbar/auditor/pkg/data/id"
	audprm "github.com/nabbar/auditor/pkg/data/params"
	audpkg "github.com/nabbar/auditor/pkg/data/pkg"
	audrep "github.com/nabbar/auditor/pkg/data/reports"
	audsrc "github.com/nabbar/auditor/pkg/data/src"
	audsts "github.com/nabbar/auditor/pkg/data/status"
	audtps "github.com/nabbar/auditor/pkg/data/types"
)

// mdl is the concrete implementation of the Entry interface.
//
// It stores the identity, the package reference, the name, the code type, the
// type string, the source code, the language, the parameters, the dependencies,
// the status, the summary and the reports of a single code element. Every field
// is protected by a sync.RWMutex, which makes the model safe for concurrent
// use.
type mdl struct {
	// mx protects access to all fields of the model. Read accessors acquire a
	// read lock (RLock/RUnlock) and write accessors acquire a write lock
	// (Lock/Unlock).
	mx sync.RWMutex

	// id is the unique identifier for this code entry. It is derived from the
	// full path of the package and the name of the code element.
	id audids.ID

	// pk is the identifier of the package that contains this code entry. The
	// package itself is resolved on demand through the resolver registered with
	// RegisterGetPackage.
	pk audids.ID

	// nm is the name of the code element, for example the name of a function
	// or a variable within its containing package.
	nm string

	// tc is the code type of the entry, for example function, method, variable,
	// or constant.
	tc audtps.CodeType

	// ts is the type string that further qualifies the code type, for example
	// the return type of a function or the type of a variable.
	ts string

	// src is the source code content associated with this entry.
	src audsrc.Source

	// lng is the language identifier for the source code, for example "go" for
	// Go source files.
	lng string

	// inp contains the input parameters for this entry, keyed by their position
	// in the function signature.
	inp map[int]audprm.Params

	// out contains the output parameters for this entry, keyed by their position
	// in the function signature.
	out map[int]audprm.Params

	// dep contains the identifiers of the entries that this entry depends on.
	// The dependencies are stored as identifiers only and are resolved on demand
	// through the resolver registered with RegisterGetEntry.
	dep []audids.ID

	// sts is the bit-field status that tracks the completion of processing
	// phases: parsing, vendor resolution, analysis, and audit reports.
	sts audsts.Status

	// sum is the summary description of the code entry, providing a concise
	// overview of the purpose and functionality of this code element.
	sum string

	// rep stores the reports associated with this code entry, keyed by report
	// name.
	rep map[string]audrep.Report
}

// GetPkg returns the package that contains this code entry.
//
// The package is resolved on demand through the resolver that has been
// registered with RegisterGetPackage. If the package ID is zero or the
// package cannot be found, nil is returned.
//
// Returns:
//   - audpkg.Package: The package instance associated with this entry, or nil if
//     the package ID is 0 or the package cannot be found.
func (o *mdl) GetPkg() audpkg.Package {
	if id := o.GetPkgId(); id == 0 {
		return nil
	} else if pk := getPackage(id); pk == nil {
		return nil
	} else {
		return pk
	}
}

// GetPkgId returns the identifier of the package that contains this code
// entry.
//
// The access is protected by a read lock.
//
// Returns:
//   - audids.ID: The identifier of the package containing this entry, or 0 if no package is associated.
func (o *mdl) GetPkgId() audids.ID {
	o.mx.RLock()
	defer o.mx.RUnlock()

	return o.pk
}

// GetPkgFullPath returns the full path of the package that contains this
// code entry.
//
// The full path is derived from the package that contains this entry. If
// the package cannot be retrieved, an empty string is returned.
func (o *mdl) GetPkgFullPath() string {
	if id := o.GetPkgId(); id == 0 {
		return ""
	} else if pk := getPackage(id); pk == nil {
		return ""
	} else {
		return pk.GetFullPath()
	}
}

// GetName returns the name of this code entry.
//
// The name is the identifier of the code element within its package, for
// example the name of a function or a variable. The access is protected by
// a read lock.
//
// Returns:
//   - string: The name of this code entry (e.g., function name, variable name).
func (o *mdl) GetName() string {
	o.mx.RLock()
	defer o.mx.RUnlock()

	return o.nm
}

// GetFullPath returns the complete path of this code entry by joining the
// full path of the containing package with the name of the entry.
//
// The path is constructed using filepath.Join so that the OS-specific
// separator is used. If the package cannot be retrieved, an empty string is
// returned.
//
// Returns:
//   - string: The full path combining the package path and entry name, or an empty string
//     if the package cannot be retrieved.
func (o *mdl) GetFullPath() string {
	if pk := o.GetPkg(); pk == nil {
		return ""
	} else {
		return filepath.Join(pk.GetFullPath(), o.GetName())
	}
}

// SetType sets the code type of this code entry and the type string that
// qualifies it.
//
// The code type categorizes the code element (for example, function, method,
// variable, constant), and the type string provides additional information
// about its precise type. The operation is thread-safe.
//
// Parameters:
//   - c: The code type of the code element.
//   - s: The type string of the code element.
func (o *mdl) SetType(c audtps.CodeType, s string) {
	o.mx.Lock()
	defer o.mx.Unlock()

	o.tc = c
	o.ts = s
}

// GetType returns the code type and its associated type string.
//
// The code type categorizes the code element (for example, function, method,
// variable, constant), and the type string provides additional information
// about its precise type. The access is protected by a read lock.
//
// Returns:
//   - audtps.CodeType: The code type of the code element.
//   - string: The type string of the code element.
func (o *mdl) GetType() (audtps.CodeType, string) {
	o.mx.RLock()
	defer o.mx.RUnlock()

	return o.tc, o.ts
}

// GetTypeString generates a formatted string representation of the code type
// and of its associated type string.
//
// If the type string is non-empty and not equal (case-insensitive) to the
// CodeType's own String() representation, the result is formatted as
// "CodeType: TypeString". Otherwise, only the CodeType.String() representation
// is returned, which prevents redundant output when the type string is
// identical to the code type name.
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

// GetTypeCode returns the code type of this code entry.
//
// This is equivalent to calling GetType and discarding the type string.
func (o *mdl) GetTypeCode() audtps.CodeType {
	c, _ := o.GetType()
	return c
}

// GetSource returns the source code content associated with this entry.
//
// If the internal source is nil, a new source is created from nil bytes by
// calling audsrc.New(nil). The access is protected by a read lock.
//
// Returns:
//   - audsrc.Source: The source code content, or a new source created from nil bytes if none is available.
func (o *mdl) GetSource() audsrc.Source {
	o.mx.RLock()
	defer o.mx.RUnlock()

	if o.src == nil {
		return audsrc.New(nil)
	}

	return o.src
}

// GetLang returns the language identifier for the source code.
//
// The language identifier is a string that specifies the programming language
// of the source code, for example "go" for Go source files. The access is
// protected by a read lock.
//
// Returns:
//   - string: The language identifier for the source code.
func (o *mdl) GetLang() string {
	o.mx.RLock()
	defer o.mx.RUnlock()

	return o.lng
}

// IsVendor returns true if the containing package of this code entry is a
// vendor package.
//
// A vendor package is typically a third-party dependency managed by Go's
// vendor system. If the package cannot be retrieved, false is returned.
//
// Returns:
//   - bool: true if the entry belongs to a vendor package, false otherwise.
func (o *mdl) IsVendor() bool {
	if pk := o.GetPkg(); pk == nil {
		return false
	} else {
		return pk.IsVendor()
	}
}

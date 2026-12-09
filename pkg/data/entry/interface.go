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
	"encoding"
	"encoding/json"
	"path/filepath"
	"sync"

	"github.com/fxamacker/cbor/v2"
	auddat "github.com/nabbar/auditor/pkg/data"
	audids "github.com/nabbar/auditor/pkg/data/id"
	audprm "github.com/nabbar/auditor/pkg/data/params"
	audpkg "github.com/nabbar/auditor/pkg/data/pkg"
	audsrc "github.com/nabbar/auditor/pkg/data/src"
	audsts "github.com/nabbar/auditor/pkg/data/status"
	audtps "github.com/nabbar/auditor/pkg/data/types"
	"github.com/nabbar/auditor/pkg/uxi"
)

// FuncEnt is a function type that creates and returns a new Entry instance.
//
// It is used as a factory function to instantiate Entry implementations, for
// example when the caller needs to create entries dynamically without knowing
// the concrete type at compile time.
type FuncEnt func() Entry

// Entry is the interface that represents a code element managed by the
// auditor.
//
// The Entry interface embeds the generic auddat.Data[Entry] contract, which
// provides a shared foundation for identity, status, summary, equality,
// reports, and serialization. On top of this base, Entry adds accessors and
// mutators specific to a code element.
//
// The interface also embeds the JSON and CBOR marshaler/unmarshaler
// interfaces, so that entries can be serialized and deserialized in multiple
// formats (JSON and CBOR).
//
// The concrete implementation is the unexported mdl struct, which is returned
// by the New and Empty constructors and accessed exclusively through this
// interface.
type Entry interface {
	json.Marshaler
	json.Unmarshaler
	cbor.Marshaler
	cbor.Unmarshaler
	encoding.BinaryMarshaler
	encoding.BinaryUnmarshaler

	// Data interface implementation for entry-specific operations.
	//
	// This embedded interface provides common data management capabilities such as:
	// - ID generation and management
	// - Status tracking
	// - Data representation and serialization
	auddat.Data[Entry]

	// GetPkg returns the package that contains this code entry.
	//
	// The package is resolved on demand through the resolver that has been
	// registered with RegisterGetPackage. If the package ID is zero or the
	// package cannot be found, nil is returned.
	GetPkg() audpkg.Package

	// GetPkgId returns the identifier of the package that contains this code
	// entry.
	//
	// The package itself is resolved on demand through the resolver that has
	// been registered with RegisterGetPackage.
	//
	// Returns:
	//   - audids.ID: The identifier of the containing package.
	GetPkgId() audids.ID

	// GetPkgFullPath returns the full path of the package that contains this
	// code entry.
	//
	// The full path is derived from the package that contains this entry. If
	// the package cannot be retrieved, an empty string is returned.
	GetPkgFullPath() string

	// GetName returns the name of this code entry.
	//
	// The name is the identifier of the code element within its package, for
	// example the name of a function or a variable.
	GetName() string

	// GetFullPath returns the complete path of this code entry by joining the
	// full path of the containing package with the name of the entry.
	//
	// The path is constructed using filepath.Join so that the OS-specific
	// separator is used. If the package cannot be retrieved, an empty string is
	// returned.
	GetFullPath() string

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
	SetType(audtps.CodeType, string)

	// GetType returns the code type and its associated type string.
	//
	// The code type categorizes the code element (for example, function, method,
	// variable, constant), and the type string provides additional information
	// about its precise type.
	//
	// Returns:
	//   - audtps.CodeType: The code type of the code element.
	//   - string: The type string of the code element.
	GetType() (audtps.CodeType, string)

	// GetTypeString generates a formatted string representation of the code
	// type and of its associated type string.
	//
	// When the type string is not empty and is not equal (case-insensitive) to
	// the CodeType's own String() representation, the result is formatted as
	// "CodeType: TypeString". Otherwise, only the CodeType.String() representation
	// is returned, which prevents redundant output when the type string is
	// identical to the code type name. This provides a human-readable
	// representation of the type of the code element, for display and logging
	// purposes.
	//
	// Returns:
	//   - string: The formatted string representation of the code type and of
	//     the type string.
	GetTypeString() string

	// GetTypeCode returns the code type of this code entry.
	//
	// This is equivalent to calling GetType and discarding the type string.
	GetTypeCode() audtps.CodeType

	// GetSource returns the source code content associated with this entry.
	//
	// If the internal source is nil, a new source is created from nil bytes
	// by calling audsrc.New(nil).
	GetSource() audsrc.Source

	// GetLang returns the language identifier for the source code.
	//
	// The language identifier is a string that specifies the programming
	// language of the source code, for example "go" for Go source files.
	GetLang() string

	// IsVendor returns true if the containing package of this code entry is a
	// vendor package.
	//
	// A vendor package is typically a third-party dependency managed by Go's
	// vendor system. If the package cannot be retrieved, false is returned.
	IsVendor() bool

	// GetInputs returns the input parameters for this code entry.
	//
	// For functions or methods, these represent the parameters accepted by the
	// code element. The parameters are keyed by their position in the function
	// signature. A copy of the internal map is returned, and each parameter
	// value is cloned, so the caller may safely modify the returned map and its
	// entries without affecting the entry.
	GetInputs() map[int]audprm.Params

	// GetOutputs returns the output parameters for this code entry.
	//
	// For functions or methods, these represent the return values of the code
	// element. The parameters are keyed by their position. A copy of the internal
	// map is returned, and each parameter value is cloned, so the caller may
	// safely modify the returned map and its entries without affecting the
	// entry.
	GetOutputs() map[int]audprm.Params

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
	GetDepend() []Entry

	// GetDependIds returns a copy of the dependency identifiers of this code
	// entry.
	//
	// A copy is returned so that the caller cannot alter the state of the entry
	// by modifying the returned slice.
	GetDependIds() []audids.ID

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
	GetDependTree() map[uint64]Entry

	// GetDependTreeUI is the same as GetDependTree but accepts a logging manager
	// for verbose output during the traversal.
	GetDependTreeUI(uxi.Manager) map[uint64]Entry

	// GetInput returns a deep copy of the input parameter at the given position.
	//
	// If no parameter exists at the given position, or if the stored parameter is
	// nil or empty, nil is returned. The access is protected by a read lock.
	GetInput(i int) audprm.Params

	// GetOutput returns a deep copy of the output parameter at the given position.
	//
	// If no parameter exists at the given position, or if the stored parameter is
	// nil or empty, nil is returned. The access is protected by a read lock.
	GetOutput(i int) audprm.Params

	// SetInputs replaces all input parameters of this code entry with the
	// provided map.
	//
	// The provided map is copied, so subsequent modifications to the original
	// map do not affect the entry. The operation is thread-safe.
	//
	// Parameters:
	//   - p: The map of input parameters, keyed by position.
	SetInputs(map[int]audprm.Params)

	// AddInput appends a single input parameter to this code entry.
	//
	// The parameter is stored at the next available position: position 0 when
	// the entry holds no input parameter yet, otherwise one past the highest
	// existing position, so an existing parameter is never overwritten even
	// when the map is sparse.
	//
	// Parameters:
	//   - p: The input parameter to add.
	AddInput(audprm.Params)

	// SetOutputs replaces all output parameters of this code entry with the
	// provided map.
	//
	// The provided map is copied, so subsequent modifications to the original
	// map do not affect the entry. The operation is thread-safe.
	//
	// Parameters:
	//   - p: The map of output parameters, keyed by position.
	SetOutputs(map[int]audprm.Params)

	// AddOutput appends a single output parameter to this code entry.
	//
	// The parameter is stored at the next available position: position 0 when
	// the entry holds no output parameter yet, otherwise one past the highest
	// existing position, so an existing parameter is never overwritten even
	// when the map is sparse.
	//
	// Parameters:
	//   - p: The output parameter to add.
	AddOutput(audprm.Params)

	// AddDepend adds one or more dependency identifiers to this code entry.
	//
	// Duplicate identifiers are deduplicated: if an identifier already exists,
	// it is not added again. Zero identifiers are ignored. The operation is
	// thread-safe.
	//
	// Parameters:
	//   - f: One or more dependency identifiers to add.
	AddDepend(...audids.ID)

	// UpdInput updates the input parameter at the given position.
	//
	// If no parameter exists at the given position, the call is a no-op.
	// The operation is thread-safe.
	//
	// Parameters:
	//   - i: The position of the input parameter to update.
	//   - p: The new input parameter.
	UpdInput(i int, p audprm.Params)

	// UpdOutput updates the output parameter at the given position.
	//
	// If no parameter exists at the given position, the call is a no-op.
	// The operation is thread-safe.
	//
	// Parameters:
	//   - i: The position of the output parameter to update.
	//   - p: The new output parameter.
	UpdOutput(i int, p audprm.Params)

	// DelInputs removes all input parameters from this code entry.
	//
	// The internal map is replaced with a new empty map. The operation is
	// thread-safe.
	DelInputs()

	// DelOutputs removes all output parameters from this code entry.
	//
	// The internal map is replaced with a new empty map. The operation is
	// thread-safe.
	DelOutputs()

	// DelDepend removes specific dependencies by ID from this code entry.
	//
	// If one or more IDs are provided, only the dependencies that match are
	// removed. Zero IDs in the dependency list are also removed. If no IDs are
	// provided, all dependencies are removed. The operation is thread-safe.
	//
	// Parameters:
	//   - id: One or more dependency IDs to remove. If empty, all dependencies
	//     are removed.
	DelDepend(...audids.ID)
}

// New creates and returns a new Entry instance with the specified package
// identifier, source name, type, code type, language, and source code.
//
// This constructor initializes a new Entry with the following properties:
//   - An identifier for the entry, generated from the full path of the package
//     and the name of the source, using audids.GenID.
//   - The identifier of the package that contains the entry.
//   - A source name, for example the name of the function or of the variable.
//   - A type string, that provides the additional type information.
//   - A code type, for example a function or a variable.
//   - The content of the source code, wrapped in an audsrc.Source.
//   - The identifier of the language of the source code.
//
// New returns nil when one of these conditions is met:
//   - The provided package ID is 0 (invalid).
//   - The package cannot be retrieved from the ID through the registered
//     resolver.
//
// The returned Entry instance is thread-safe and uses a sync.RWMutex for
// concurrent access.
//
// Note:
//   - The package is resolved through the resolver that has been registered
//     with RegisterGetPackage. When no resolver has been registered, the
//     internal getPackage function returns nil, causing New to return nil.
//
// Parameters:
//   - id: The ID of the package containing this entry.
//   - srcName: The name of the code element, for example the name of the
//     function or of the variable.
//   - srcType: The additional type information for the specific code types.
//   - srcCode: The code type of the code element, for example a function or a
//     variable.
//   - lng: The identifier of the language of the source code.
//   - src: The actual content of the source code, as a byte slice.
//
// Returns:
//   - Entry: A new Entry instance, or nil when the initialization fails.
func New(id audids.ID, srcName, srcType string, srcCode audtps.CodeType, lng string, src []byte) Entry {
	var pp string

	if id == 0 {
		return nil
	}

	if p := getPackage(id); p == nil {
		return nil
	} else {
		pp = p.GetFullPath()
	}

	return &mdl{
		mx:  sync.RWMutex{},
		id:  audids.GenID(filepath.Join(pp, srcName)),
		pk:  id,
		nm:  srcName,
		tc:  srcCode,
		ts:  srcType,
		src: audsrc.New(src),
		lng: lng,
		inp: nil,
		out: nil,
		dep: nil,
		sts: audsts.None,
		sum: "",
		rep: nil,
	}
}

// Empty creates and returns a new Entry instance with all fields set to their
// zero values.
//
// This function is useful for creating placeholder entries or for testing
// purposes where a valid Entry instance is needed but no actual data is
// available. The returned entry has an ID of 0, an empty name, and all other
// fields set to their zero values.
//
// The returned Entry instance is thread-safe and uses a sync.RWMutex for
// concurrent access.
//
// Returns:
//   - Entry: A new Entry instance with all fields initialized to their zero values
func Empty() Entry {
	return &mdl{
		mx:  sync.RWMutex{},
		id:  0,
		pk:  0,
		nm:  "",
		tc:  0,
		ts:  "",
		src: nil,
		lng: "",
		inp: nil,
		out: nil,
		dep: nil,
		sts: 0,
		sum: "",
		rep: nil,
	}
}

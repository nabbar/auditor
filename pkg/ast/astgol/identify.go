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

package astgol

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"path/filepath"
	"strings"
	"sync"

	astgen "github.com/nabbar/auditor/pkg/ast/generic"
	audids "github.com/nabbar/auditor/pkg/data/id"
	auddbm "github.com/nabbar/auditor/pkg/data/manager"
	audmod "github.com/nabbar/auditor/pkg/data/mod"
	audtps "github.com/nabbar/auditor/pkg/data/types"
	auduxi "github.com/nabbar/auditor/pkg/uxi"
	spfcbr "github.com/spf13/cobra"
)

// Lang is the human-readable name of the Go programming language.
// It is used throughout the auditor framework to label Go-specific
// AST operations, display the language type in output, and
// distinguish Go-related functionality from other supported languages.
const Lang = "Go"

// flgGo controls whether Go language parsing is enabled.
// It is set by the "lang-go" command-line flag and acts as a
// runtime configuration switch: when false, all Go-specific AST
// identification and parsing operations are skipped.
var flgGo bool

// flgFlags holds the build flags passed via the "lang-go-flags"
// command-line option. These flags are forwarded to the Go toolchain
// when loading packages through x/tools/go/packages.
var flgFlags []string

// AddFlags registers the command-line flags that control Go language
// parsing. It adds the "lang-go" flag to enable or disable Go support
// and the "lang-go-flags" flag to pass build flags to the Go toolchain.
func AddFlags(cmd *spfcbr.Command) {
	cmd.PersistentFlags().BoolVar(&flgGo, "lang-go", true, "Allow enable language Go")
	cmd.PersistentFlags().StringSliceVar(&flgFlags, "lang-go-flags", nil, "Specify build flags for Go files like '-tags=tag1 tag2 tag3', '-installsuffix cgo' or '-race' (can be specified multiple times)")
}

// Identify determines whether the given file path points to a
// Go module definition file (go.mod). It returns false when:
//   - Go language parsing is disabled via the "lang-go" flag.
//   - The file resides under a "vendor" directory (vendored modules are excluded).
//   - The file resides under a "_test" or "/test" directory (test modules are excluded).
//   - The file's base name is not "go.mod".
//
// Parameters:
//   - file: the absolute or relative file path to evaluate. Identify checks
//     whether this path points to a Go module definition file (go.mod) by
//     examining the file's base name and its parent directory.
//
// Returns:
//   - bool: true if the file is a valid go.mod file located outside of
//     vendor and test directories and Go parsing is enabled; false otherwise.
//     The result is computed by checking the lang-go flag, excluding paths
//     containing "vendor" or "_test"/"/test", and verifying the base name
//     equals "go.mod".
func Identify(file string) bool {
	if !flgGo {
		return false
	}

	var fld = filepath.Dir(file)

	// Exclude vendor directories from processing
	if strings.Contains(fld, "vendor") {
		return false
	}

	// Exclude test directories from processing
	if strings.Contains(fld, "_test") || strings.Contains(fld, sep+"test") {
		return false
	}

	// Check if Go language parsing is enabled and verify if the file matches the go.mod pattern.
	return filepath.Base(file) == "go.mod"
}

// GetAST creates and returns a new AST parser instance for Go module files.
// It validates that the supplied file is a valid go.mod file via Identify, and
// that the provided Linker manager is non-nil and non-empty. On success it
// constructs a *mdl struct with a sync.RWMutex for concurrency safety, the UXI
// manager for logging, the Linker for AST element storage, the file's parent
// directory, the file base name, a nil Module factory, and a byte-cache map.
// It also populates the handler map with set/update callback pairs for each
// AST entry type: EntryFunction, EntryStruct, EntryInterface, EntryPrimitive,
// EntryCustom, EntryConstant, and EntryVariable.
//
// Parameters:
//   - uim: the UXI manager (auduxi.Manager) used for logging and status
//     reporting during AST parsing operations.
//   - mgr: the AST manager (auddbm.Linker) used to store and retrieve AST
//     elements such as functions, structs, interfaces, constants, and variables.
//     It must be non-nil and non-empty.
//   - file: the absolute or relative path to the go.mod file that defines
//     the Go module to be parsed.
//
// Returns:
//   - astgen.AST: a new AST parser instance (*mdl) configured for the given
//     Go module, containing a handler map with set/update callbacks for each
//     AST entry type, a source code cache, and an AST file cache.
//   - error: nil on success; an error if the file is not a valid go.mod or
//     the manager is invalid.
func GetAST(uim auduxi.Manager, mgr *auddbm.Linker, file string) (astgen.AST, error) {
	// Validate that the provided file is a valid Go module file before creating AST.
	if !Identify(file) {
		return nil, fmt.Errorf("invalid file name go.mod for file %s", file)
	}

	if mgr == nil || mgr.IsEmpty() {
		return nil, errors.New("invalid DB manager")
	}

	// Create and return a new AST parser instance configured for Go module files.
	m := &mdl{
		x: sync.RWMutex{},
		u: uim,
		a: mgr,
		d: filepath.Dir(file),
		f: filepath.Base(file),
		m: func() audmod.Module {
			return nil
		},
		c: make(map[string][]byte),
	}

	m.h = map[audtps.CodeType]map[bool]func(context.Context, audids.ID, string, *ast.File, ast.Node){
		audtps.EntryFunction: {
			false: m.setFunc,
			true:  m.updFunc,
		},
		audtps.EntryStruct: {
			false: m.setStruct,
			true:  m.updStruct,
		},
		audtps.EntryInterface: {
			false: m.setInterface,
			true:  m.updInterface,
		},
		audtps.EntryPrimitive: {
			false: m.setPrimitive,
			true:  m.updPrimitive,
		},
		audtps.EntryCustom: {
			false: m.setCustom,
			true:  m.updCustom,
		},
		audtps.EntryConstant: {
			false: m.setConstant,
			true:  m.updConstant,
		},
		audtps.EntryVariable: {
			false: m.setVariable,
			true:  m.updVariable,
		},
	}

	return m, nil
}

// Pattern returns the file pattern used to detect Go module entry points.
// When Go language parsing is enabled, it returns []string{"go.mod"}. When
// the "lang-go" flag is disabled, it returns nil. Go source files (*.go) and
// test files (*_test.go) are not listed here because they are handled through
// the package loading mechanism in parsePackage rather than pattern-based
// detection.
//
// Parameters:
//   - none: this function has no parameters. It reads the global flgGo flag
//     to determine whether Go language parsing is enabled.
//
// Returns:
//   - []string: a slice containing the file pattern used to detect Go module
//     entry points. When Go parsing is enabled, returns []string{"go.mod"};
//     when disabled, returns nil.
func Pattern() []string {
	// Return patterns only if Go language parsing is enabled via the lang-go flag.
	if !flgGo {
		return nil
	}

	// Return the standard Go module file pattern.
	// This is the entry point for Go language detection in the auditor tool.
	return []string{"go.mod"}
}

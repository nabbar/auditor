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
	"fmt"
	"go/ast"
	"go/token"
	"strings"

	audent "github.com/nabbar/auditor/pkg/data/entry"
	audids "github.com/nabbar/auditor/pkg/data/id"
	audtps "github.com/nabbar/auditor/pkg/data/types"
)

// primitives is the lookup table for Go primitive type names, used during AST parsing to
// classify type specifications as built-in primitives rather than user-defined types.
//
// The map contains all standard language types: boolean, string, integer variants (int, int8,
// int16, int32, int64, uint, uint8, uint16, uint32, uint64, uintptr), floating-point types
// (float32, float64), complex types (complex64, complex128), numeric aliases (rune, byte),
// and structural special types (any, error, interface, func). A type identifier that appears
// in this map is considered a primitive and will not be treated as an importable or
// resolvable symbol.
var primitives = map[string]bool{
	"any":        true,
	"bool":       true,
	"byte":       true,
	"complex64":  true,
	"complex128": true,
	"error":      true,
	"func":       true,
	"float32":    true,
	"float64":    true,
	"int":        true,
	"int8":       true,
	"int16":      true,
	"int32":      true,
	"int64":      true,
	"interface":  true,
	"uint":       true,
	"uint8":      true,
	"uint16":     true,
	"uint32":     true,
	"uint64":     true,
	"uintptr":    true,
	"rune":       true,
	"string":     true,
}

// builtins is the lookup table for Go built-in function names, used during AST parsing
// to distinguish language-provided operations from resolvable symbol references.
//
// The map contains all standard library-provided functions: append, cap, clear, close,
// complex, copy, delete, imag, iota, len, make, max, min, new, panic, print, println,
// real, and recover. A call expression whose identifier matches an entry in this map is
// treated as a language intrinsic and will not be treated as an importable or resolvable
// symbol.
var builtins = map[string]bool{
	"append":  true,
	"cap":     true,
	"clear":   true,
	"close":   true,
	"complex": true,
	"copy":    true,
	"delete":  true,
	"imag":    true,
	"iota":    true,
	"len":     true,
	"make":    true,
	"max":     true,
	"min":     true,
	"new":     true,
	"panic":   true,
	"print":   true,
	"println": true,
	"real":    true,
	"recover": true,
}

// processNode dispatches an AST declaration node to the appropriate set or update
// handler based on its type. For vendor packages, only exported declarations are
// processed. It classifies the node into a CodeType (EntryFunction, EntryStruct,
// EntryInterface, EntryPrimitive, EntryConstant, EntryVariable, or EntryCustom) and then looks up
// the corresponding handler in the handler map o.h, keyed by CodeType and the
// isUpdate flag. When isUpdate is false the "set" handler is called; when true
// the "upd" handler is called.
// Parameters:
//   - ctx context.Context: the context for cancellation checks during node
//     processing. It is passed to handler functions and to parseExprCode.
//   - pkg audids.ID: the package identifier that owns this AST node. It is
//     used to look up the package in the AST manager and to associate
//     entries with the correct package during handler dispatch.
//   - fs string: the absolute file path of the source file containing this
//     AST node. It is used for logging, for the vendor-path check, and is
//     passed to handler functions.
//   - afs *ast.File: the parsed AST file node. It provides access to the
//     file-level declarations and is passed to handler functions for context.
//   - node ast.Node: the AST declaration node to process. It is classified
//     into a CodeType and dispatched to the appropriate handler.
//   - isUpdate bool: when false the "set" handler is called (initial
//     registration during Step2/Step3); when true the "upd" handler is
//     called (cross-file dependency resolution during Step4).
//
// Returns:
//   - (none): this function is void. It dispatches to handler functions
//     which create or update entries in the AST manager. Errors are logged
//     via the UXI manager rather than returned.
func (o *mdl) processNode(ctx context.Context, pkg audids.ID, fs string, afs *ast.File, node ast.Node, isUpdate bool) {
	// For vendor packages, only exported declarations (uppercase name) are processed.
	if strings.Contains(fs, "/vendor/") {
		if !isExportedNode(node) {
			return
		}
	}

	var tcd audtps.CodeType

	switch t := node.(type) {
	case *ast.FuncDecl:
		tcd = audtps.EntryFunction

	case *ast.TypeSpec:
		if t.Type == nil {
			return
		}

		switch t.Type.(type) {
		case *ast.StructType:
			tcd = audtps.EntryStruct
		case *ast.InterfaceType:
			tcd = audtps.EntryInterface
		default:
			// Use parseExprCode to classify the type expression.
			// A TypeSpec can only be struct/interface when its AST node is one.
			// Any other expression classified as struct/interface/function by
			// parseExprCode (e.g., `type MyTime time.Time` or `type Handler func(...)`) must
			// be handled as a custom type, otherwise it would be routed to setStruct /
			// setInterface / setFunc, which all fail their node type-assertion.
			tpc, _, iok := o.parseExprCode(ctx, fs, t.Type)
			if !iok {
				o.u.ErrorStack("[processNode] trigger error on identify type", fmt.Errorf("[File %s] cannot identify type %s", fs, t.Type))
				return
			}

			tcd = o.normalizeTypeSpecCode(tpc, t)
		}

	case *ast.GenDecl:
		switch t.Tok {
		case token.CONST:
			tcd = audtps.EntryConstant
		case token.VAR:
			tcd = audtps.EntryVariable
		case token.TYPE:
			for _, spec := range t.Specs {
				if ts, ok := spec.(*ast.TypeSpec); ok {
					o.processNode(ctx, pkg, fs, afs, ts, isUpdate)
				}
			}
			return
		default:
			return
		}

		for _, spec := range t.Specs {
			if vs, ok := spec.(*ast.ValueSpec); ok {
				if fnMap, exists := o.h[tcd]; exists {
					if fn, k := fnMap[isUpdate]; k && fn != nil {
						o.u.Info("calling processNode function for type %s", tcd)
						fn(ctx, pkg, fs, afs, vs)
					}
				}
			}
		}

		return

	default:
		return
	}

	if fnMap, exists := o.h[tcd]; exists {
		if fn, ok := fnMap[isUpdate]; ok && fn != nil {
			o.u.Info("calling processNode function for type %s", tcd)
			fn(ctx, pkg, fs, afs, node)
		}
	}
}

// findEntry retrieves an entry by package ID and entry name.
// It first validates that the package exists, then searches for
// the entry by name within that package. It returns the entry and
// a nil error on success, or nil with an error if the package or
// entry cannot be found.
//
// Parameters:
//   - pkg audids.ID: the package identifier to search within. It is used
//     to look up the package in the AST manager.
//   - name string: the entry name to search for within the package. It
//     is passed to o.a.SearchID to perform the lookup.
//
// Returns:
//   - audent.Entry: the entry found at the given name within the package,
//     or nil if the package does not exist, is empty, or the entry cannot
//     be found.
//   - error: nil on success; an error with a descriptive message if the
//     package is not found, the entry is not found, or the entry is empty.
func (o *mdl) findEntry(pkg audids.ID, name string) (audent.Entry, error) {
	var (
		eid audids.ID
		ent audent.Entry

		pdt = o.a.PkgGet(pkg)
	)

	// retrieve package
	if pdt == nil || pdt.IsEmpty() {
		return nil, fmt.Errorf("cannot find package for id: %d", pkg)
	}

	// retrieve entry
	eid = o.a.SearchID(pdt.GetFullPath(), name)
	if eid < 1 {
		return nil, fmt.Errorf("cannot find entry '%s' for package: %s (id: %d)", name, pdt.GetFullPath(), pkg)
	}

	ent = o.a.EntGet(eid)
	if ent == nil || ent.IsEmpty() {
		return nil, fmt.Errorf("cannot find entry '%s' (id: %d) for package: %s (id: %d)", name, eid, pdt.GetFullPath(), pkg)
	}

	return ent, nil
}

// parseFile iterates over all declarations in an AST file and dispatches
// each *ast.FuncDecl and *ast.GenDecl to processNode with isUpdate=false
// (the initial "set" pass). Files with no declarations are skipped.
//
// Parameters:
//   - ctx context.Context: the context for cancellation checks. It is
//     passed through to processNode for each declaration.
//   - pkg audids.ID: the package identifier that owns this file. It is
//     passed through to processNode to associate entries with the correct
//     package.
//   - fs string: the absolute file path of the source file. It is passed
//     through to processNode for logging and vendor-path checks.
//   - afs *ast.File: the parsed AST file node. Its Decls slice is iterated
//     to dispatch each FuncDecl and GenDecl to processNode.
//
// Returns:
//   - error: always returns nil. Errors from processNode are not propagated
//     since processNode is void; errors are logged via the UXI manager
//     within processNode itself.
func (o *mdl) parseFile(ctx context.Context, pkg audids.ID, fs string, afs *ast.File) error {
	if len(afs.Decls) < 1 {
		return nil
	}

	for _, adc := range afs.Decls {
		switch i := adc.(type) {
		case *ast.FuncDecl:
			o.processNode(ctx, pkg, fs, afs, i, false)
		case *ast.GenDecl:
			o.processNode(ctx, pkg, fs, afs, i, false)
		}
	}

	return nil
}

// isExportedNode checks whether the given AST node represents an exported Go
// identifier, defined as an identifier whose first character is an uppercase
// Unicode letter. It delegates to ast.IsExported for name extraction and handles
// *ast.FuncDecl, *ast.TypeSpec, *ast.ValueSpec, and *ast.GenDecl. For *ast.ValueSpec,
// if any identifier in the block is exported, the block is considered relevant.
// For *ast.GenDecl, it recursively inspects the internal specifications. Any node
// not covered by the switch returns true.
//
// Parameters:
//   - node ast.Node: the AST node to check. It is type-switched to extract
//     the identifier name and check whether it starts with an uppercase
//     Unicode letter via ast.IsExported.
//
// Returns:
//   - bool: true if the node represents an exported identifier (first character
//     is an uppercase Unicode letter); false if the node is nil or if the
//     identifier is not exported. For *ast.ValueSpec, returns true if any
//     identifier in the block is exported. For *ast.GenDecl, returns true
//     if any internal specification is exported. For node types not covered
//     by the switch, returns true.
func isExportedNode(node ast.Node) bool {
	if node == nil {
		return false
	}

	switch t := node.(type) {
	case *ast.FuncDecl:
		if t.Name != nil {
			return ast.IsExported(t.Name.Name)
		}
	case *ast.TypeSpec:
		if t.Name != nil {
			return ast.IsExported(t.Name.Name)
		}
	case *ast.ValueSpec:
		// For blocks of constants or variables, if any identifier is exported, the block is relevant.
		for _, name := range t.Names {
			if name != nil && ast.IsExported(name.Name) {
				return true
			}
		}
		return false
	case *ast.GenDecl:
		// For a block of general declarations (const, var, type), inspect the internal specifications.
		for _, spec := range t.Specs {
			if isExportedNode(spec) {
				return true
			}
		}
		return false
	}

	// By default, nodes not covered by the switch are permitted.
	return true
}

// normalizeTypeSpecCode normalizes the CodeType returned by parseExprCode for a
// TypeSpec so that types based on an imported type or a func type are classified
// as EntryCustom instead of EntryStruct, EntryInterface, or EntryFunction.
// This prevents the set/update handlers from failing their node type-assertion.
//
// Parameters:
//   - tpc audtps.CodeType: the CodeType returned by parseExprCode for the
//     TypeSpec's type expression. It may be EntryStruct, EntryInterface,
//     EntryFunction, or another CodeType that needs normalization.
//   - ts *ast.TypeSpec: the type specification node. Its Type field is
//     inspected to determine whether normalization is needed: if the type
//     is *ast.StructType or *ast.InterfaceType, no normalization is needed;
//     otherwise EntryStruct, EntryInterface, or EntryFunction are remapped
//     to EntryCustom.
//
// Returns:
//   - audtps.CodeType: the normalized CodeType. If tpc is EntryStruct,
//     EntryInterface, or EntryFunction and ts.Type is not a StructType or
//     InterfaceType, returns EntryCustom. Otherwise returns tpc unchanged.
func (o *mdl) normalizeTypeSpecCode(tpc audtps.CodeType, ts *ast.TypeSpec) audtps.CodeType {
	if ts == nil || ts.Type == nil {
		return tpc
	}

	switch ts.Type.(type) {
	case *ast.StructType:
		return tpc // already routed by processNode, nothing to normalize
	case *ast.InterfaceType:
		return tpc // already routed by processNode, nothing to normalize
	}

	switch tpc {
	case audtps.EntryStruct:
		return audtps.EntryCustom // e.g., type T time.Time
	case audtps.EntryInterface:
		return audtps.EntryCustom // e.g., type T time.Time
	case audtps.EntryFunction:
		return audtps.EntryCustom // e.g., type H func(...)
	}

	return tpc
}

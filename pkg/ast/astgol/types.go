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
	"go/build"
	"go/token"
	"go/types"
	"strings"

	audent "github.com/nabbar/auditor/pkg/data/entry"
	audids "github.com/nabbar/auditor/pkg/data/id"
	audprm "github.com/nabbar/auditor/pkg/data/params"
	audpkg "github.com/nabbar/auditor/pkg/data/pkg"
	audtps "github.com/nabbar/auditor/pkg/data/types"
)

// parseExprCode classifies an AST expression into a CodeType and returns a
// human-readable string representation of the type.
//
// It is the core recursive parser for Go AST expression types. It first attempts
// resolution via parseExprFromImports (using the type checker's Import list). If
// that fails, it falls back to syntactic analysis: identifiers are checked against
// the primitives map; struct, interface, and function types are
// classified directly; pointer, slice, array, map, channel, and generic types are
// recursed into. If the expression cannot be classified, it returns EntryNone,
// the fallback string "unknown", and false.
// Parameters:
//   - ctx: the context used for cancellation checks during recursive type
//     resolution. If the context is cancelled, the function returns early.
//   - fs: the file path string associated with the expression, used to
//     resolve imported package scopes via parseExprFromImports.
//   - expr: the AST expression node to classify. It can be any of the
//     standard Go expression types (Ident, StarExpr, ArrayType, MapType,
//     etc.).
//
// Returns:
//   - audtps.CodeType: the classification of the expression into one of
//     the known code types (EntryPrimitive, EntryCustom, EntryStruct,
//     EntryInterface, EntryFunction, EntryNone).
//   - string: a human-readable string representation of the resolved type.
//   - bool: true if the expression was successfully classified; false if
//     the expression is nil, the context was cancelled, or the type could
//     not be determined.
func (o *mdl) parseExprCode(ctx context.Context, fs string, expr ast.Expr) (audtps.CodeType, string, bool) {
	// Validate that the expression is not nil
	if expr == nil {
		return audtps.EntryNone, "", false
	}

	// Check for context cancellation to prevent processing when cancelled
	if ctx.Err() != nil {
		return audtps.EntryNone, "", false
	}

	// Attempt robust resolution via the scopes of imported packages
	if cdt, str, ok := o.parseExprFromImports(fs, expr); ok {
		return cdt, str, true
	}

	// Fallback to standard syntactic analysis if not found via imports
	// Analyze different types of AST expressions based on their node type
	switch t := expr.(type) {
	case *ast.Ident:
		// Handle identifier expressions (simple names like "int", "string")
		if primitives[t.Name] {
			if t.Name == "func" {
				return audtps.EntryFunction, t.Name, true
			}
			return audtps.EntryPrimitive, t.Name, true
		}
		return audtps.EntryCustom, t.Name, true

	case *ast.FuncType:
		// Handle function type expressions (e.g., func() int)
		return audtps.EntryFunction, "func", true

	case *ast.FuncLit:
		// Function literal (ex: func() *T {...}): classified by its FuncType.
		return o.parseExprCode(ctx, fs, t.Type)

	case *ast.StructType:
		// Handle struct type expressions (e.g., struct{ field int })
		return audtps.EntryStruct, "struct", true

	case *ast.InterfaceType:
		// Handle interface type expressions (e.g., interface{ Method() })
		return audtps.EntryInterface, "interface", true

	case *ast.SelectorExpr:
		// Handles imported types like "time.Time" or "http.Request".
		// Same schema on the root ident of CallExpr/SelectorExpr chains:
		// exact resolution of the import path via the type checker first
		// (resolveRootIdent walks the chain to the root ident); the
		// representation keeps the alias (O2), fallback unchanged.
		if idt := o.resolveRootIdent(ctx, t.X); idt != nil {
			if _, found := o.resolveImportPath(fs, idt); found {
				if ident, ok := t.X.(*ast.Ident); ok {
					return audtps.EntryCustom, ident.Name + "." + t.Sel.Name, true
				}
				return audtps.EntryCustom, t.Sel.Name, true
			}
		}
		if ident, ok := t.X.(*ast.Ident); ok {
			return audtps.EntryCustom, ident.Name + "." + t.Sel.Name, true
		}
		return audtps.EntryCustom, t.Sel.Name, true

	case *ast.StarExpr:
		// Handles pointers (e.g., *int). We add "*" to the underlying type.
		tcd, tst, ok := o.parseExprCode(ctx, fs, t.X)
		return tcd, "*" + tst, ok

	case *ast.ArrayType:
		// Handles slices and arrays (e.g., []string).
		tcd, tst, ok := o.parseExprCode(ctx, fs, t.Elt)
		return tcd, "[]" + tst, ok

	case *ast.MapType:
		// Handles maps (e.g., map[string]int).
		_, keyStr, _ := o.parseExprCode(ctx, fs, t.Key)
		tcd, valStr, ok := o.parseExprCode(ctx, fs, t.Value)
		return tcd, "map[" + keyStr + "]" + valStr, ok

	case *ast.Ellipsis:
		// Handles ellipsis (e.g., ...string).
		tcd, tst, ok := o.parseExprCode(ctx, fs, t.Elt)
		return tcd, "..." + tst, ok

	case *ast.ChanType:
		// Handles channel (e.g., chan []struct{}).
		tcd, tst, ok := o.parseExprCode(ctx, fs, t.Value)
		return tcd, "chan " + tst, ok

	case *ast.IndexExpr:
		// Handles generic types with a single argument (e.g., Collection[Module])
		tcd, tstX, okX := o.parseExprCode(ctx, fs, t.X)
		_, txtS, okS := o.parseExprCode(ctx, fs, t.Index)
		return tcd, tstX + "[" + txtS + "]", okX && okS

	case *ast.IndexListExpr:
		// Handles generic types with multiple arguments (e.g., Collection[Module, Package])
		var (
			tstS []string
			okS  = true
		)

		tcd, tstX, okX := o.parseExprCode(ctx, fs, t.X)

		for _, idx := range t.Indices {
			_, s, k := o.parseExprCode(ctx, fs, idx)
			tstS = append(tstS, s)
			okS = okS && k
		}

		return tcd, tstX + "[" + strings.Join(tstS, ", ") + "]", okX && okS

	default:
		// Unrecognized or too complex for standard audit
		return audtps.EntryNone, "unknown", false
	}
}

// getParams extracts parameter information from an AST field and creates parameter objects.
//
// It determines the parameter type using parseExprCode, collects type dependencies
// via getTypeDepend, and recursively processes nested function or struct types to
// extract input and output parameters. For a parameter whose base type is a selector
// expression, the root identifier of the qualifier is resolved to its exact import
// path via the type checker and recorded in the Params package field; parameters
// without an external selector type are left without a package.
// For function types it collects both Params
// and Results; for struct types it collects field parameters. Parameter names are
// extracted from the field's Names list; anonymous parameters default to count 1.
// Parameters:
//   - ctx: the context for cancellation checks during recursive parameter
//     extraction.
//   - pkg: the package identifier (audids.ID) that owns this parameter
//     declaration, used for type dependency resolution.
//   - fs: the file path string associated with the parameter.
//   - afs: the parsed AST file node that contains this parameter, used
//     for resolving type references via the file's scope.
//   - en: the entry name (string) of the parent declaration (e.g., the
//     function or struct name) that contains this parameter.
//   - p: the AST field node representing a single parameter or field
//     declaration, containing the type expression and optional name.
//
// Returns:
//   - map[int]audprm.Params: a map of extracted parameter objects keyed
//     by parameter index. Contains input parameters (sin), output parameters
//     (sou), and combined parameters (prm) depending on the type.
//   - []audent.Entry: A slice of type dependency entries discovered during
//     parameter processing, representing types that this parameter depends on.
//   - error: nil on success; context error if cancelled.
func (o *mdl) getParams(ctx context.Context, pkg audids.ID, fs string, afs *ast.File, en string, p *ast.Field) (map[int]audprm.Params, []audent.Entry, error) {
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}

	var (
		ok bool

		nam string
		tcd audtps.CodeType
		tst string
		stp ast.Expr

		sin = make(map[int]audprm.Params)
		sou = make(map[int]audprm.Params)
		prm = make(map[int]audprm.Params)
		dep = make([]audent.Entry, 0)
	)

	// Determine the type classification and string representation for the parameter
	tcd, tst, ok = o.parseExprCode(ctx, fs, p.Type)

	// Extract parameter name if available
	if len(p.Names) > 0 {
		nam = p.Names[0].Name
	}

	// Collect dependencies from type specifications
	for _, et := range o.getTypeDepend(ctx, fs, afs, pkg, p.Type) {
		if et == nil || et.IsEmpty() {
			o.u.InfoData("[getParams][File %s][Entry %s] Skip empty entry while collecting dependencies from type specifications", fs, en)
			continue
		}

		dep = append(dep, et)

		if tcd == audtps.EntryNone {
			tcd = audtps.EntryDepend
		}

		if !ok {
			ok = true
		}
	}

	// Validate that parsing was successful and produced valid results
	if !ok {
		if len(nam) < 1 {
			nam = "unnamed"
		}

		e := fmt.Errorf("invalid params '%s'", nam)
		o.u.ErrorStackData(fmt.Sprintf("[getParams][File %s][Entry %s] invalid params", fs, en), p, e)

		return nil, nil, e
	}

	// Handle complex type structures that require recursive processing
	if tcd == audtps.EntryFunction || tcd == audtps.EntryStruct {
		stp = p.Type
		for {
			switch u := stp.(type) {
			case *ast.StarExpr:
				stp = u.X
				continue // continue the for loop
			case *ast.ArrayType:
				stp = u.Elt
				continue // continue the for loop
			case *ast.Ellipsis:
				stp = u.Elt
				continue // continue the for loop
			case *ast.ChanType:
				stp = u.Value
				continue // continue the for loop
			default:
				// nothing, call break following
			}

			break
		}

		// Process function types to extract parameter information
		if ft, kft := stp.(*ast.FuncType); kft {
			// Retrieving the anonymous function's input parameters
			if ft.Params != nil {
				for _, fp := range ft.Params.List {
					sPr, sDep, err := o.getParams(ctx, pkg, fs, afs, en, fp)
					if err == nil {
						for i := range sPr {
							sin[len(sin)] = sPr[i]
						}
						dep = append(dep, sDep...)
					}
				}
			}
			// Retrieving the output parameters of the anonymous function
			if ft.Results != nil {
				for _, fr := range ft.Results.List {
					sPr, sDep, err := o.getParams(ctx, pkg, fs, afs, en, fr)
					if err == nil {
						for i := range sPr {
							sou[len(sou)] = sPr[i]
						}
						dep = append(dep, sDep...)
					}
				}
			}
		} else if st, isStruct := stp.(*ast.StructType); isStruct {
			// Retrieval of anonymous structure fields (stored as Inputs)
			if st.Fields != nil {
				for _, sf := range st.Fields.List {
					sPr, sDep, err := o.getParams(ctx, pkg, fs, afs, en, sf)
					if err == nil {
						for i := range sPr {
							sin[len(sin)] = sPr[i]
						}
						dep = append(dep, sDep...)
					}
				}
			}
		}
	}

	// Determine the count of parameters (handling anonymous parameters)
	count := len(p.Names)
	if count == 0 {
		count = 1 // anonymous params
	}

	// Create parameter objects for each parameter in the field
	for i := 0; i < count; i++ {
		pr := audprm.New(tst, tcd)

		if i < len(p.Names) {
			if n := p.Names[i].Name; len(n) > 0 && n != "_" {
				pr.SetName(n)
			}
		}

		if px := o.resolveBaseTypeExpr(p.Type); px != nil {
			if sel, ok := px.(*ast.SelectorExpr); ok {
				if idt := o.resolveRootIdent(ctx, sel.X); idt != nil {
					if ipp, found := o.resolveImportPath(fs, idt); found {
						pr.SetPackage(ipp)
					}
				}
			}
		}

		if len(sin) > 0 {
			pr.SetInput(sin)
		}

		if len(sou) > 0 {
			pr.SetOutput(sou)
		}

		prm[len(prm)] = pr
	}

	return prm, dep, nil
}

// parseValueSpecType resolves the type of a ValueSpec node encountered during
// constant or variable declarations.
//
// It follows a prioritized lookup strategy: (1) explicit type on the ValueSpec,
// (2) inherited type from a preceding ValueSpec in the same GenDecl block via
// getInheritedValueSpec, (3) parseExprCode classification of the resolved type.
// If the type cannot be resolved, it returns EntryNone, an empty string, and false.
// Parameters:
//   - ctx: the context for cancellation checks during type resolution.
//   - fs: the file path string associated with the ValueSpec.
//   - afs: the parsed AST file node containing the ValueSpec, used for
//     resolving inherited types from preceding declarations.
//   - vs: the AST ValueSpec node representing a constant or variable
//     declaration, which may contain an explicit type or rely on type
//     inference from preceding declarations in the same GenDecl block.
//
// Returns:
//   - audtps.CodeType: the resolved code type classification for the
//     ValueSpec, determined by checking the explicit type, inherited type,
//     or parseExprCode classification.
//   - string: a human-readable string representation of the resolved type.
//   - bool: true if the type was successfully resolved; false if the
//     ValueSpec is nil or the type could not be determined.
func (o *mdl) parseValueSpecType(ctx context.Context, fs string, afs *ast.File, vs *ast.ValueSpec) (audtps.CodeType, string, bool) {
	if vs == nil {
		return audtps.EntryNone, "", false
	}

	tpe := vs.Type
	if tpe == nil {
		tpe, _ = o.getInheritedValueSpec(afs, vs)
	}

	if tpe != nil {
		// Same schema on the ValueSpec's selector type: exact resolution of
		// the import path via the type checker first (same chain as
		// getParams: resolveBaseTypeExpr → SelectorExpr → resolveRootIdent →
		// resolveImportPath), current delegation as fallback unchanged.
		if px := o.resolveBaseTypeExpr(tpe); px != nil {
			if sel, ok := px.(*ast.SelectorExpr); ok {
				if idt := o.resolveRootIdent(ctx, sel.X); idt != nil {
					if _, found := o.resolveImportPath(fs, idt); found {
						return o.parseExprCode(ctx, fs, tpe)
					}
				}
			}
		}
		return o.parseExprCode(ctx, fs, tpe)
	}

	return audtps.EntryNone, "", false
}

// getInheritedValueSpec finds the most recent type and value expressions declared
// before a target ValueSpec within the same GenDecl block.
//
// In Go, grouped const/var blocks allow the type to be declared once and then
// inherited by subsequent declarations (e.g., "const (a int = 1; b = 2)").
// This function walks the AST with ast.Inspect, iterating through each GenDecl
// and recording the last non-nil Type and the most recent Values before the
// target ValueSpec. When the target is found, the walk stops and the recorded
// type and values are returned.
// Parameters:
//   - afs: the parsed AST file node to walk for GenDecl blocks containing
//     the target ValueSpec.
//   - targetVs: the ValueSpec node for which to find the preceding type
//     and value expressions within the same GenDecl block.
//
// Returns:
//   - ast.Expr: the type expression from the most recent preceding ValueSpec
//     that has a non-nil Type field, or nil if no such type exists.
//   - []ast.Expr: the value expressions from the most recent preceding
//     ValueSpec that has values, or nil if no such values exist.
func (o *mdl) getInheritedValueSpec(afs *ast.File, targetVs *ast.ValueSpec) (ast.Expr, []ast.Expr) {
	if afs == nil || targetVs == nil {
		return nil, nil
	}

	var (
		fnd bool

		oldTpe ast.Expr
		oldVal []ast.Expr
	)

	ast.Inspect(afs, func(n ast.Node) bool {
		if fnd {
			return false
		}

		gd, ok := n.(*ast.GenDecl)
		if !ok {
			return true
		}

		// Reset the tracked type and values at the start of each declaration
		// block: in Go, const/var inheritance is only valid within the same
		// GenDecl block, never across two different blocks.
		oldTpe, oldVal = nil, nil

		for _, spec := range gd.Specs {
			vs, k := spec.(*ast.ValueSpec)
			if !k {
				continue
			}

			// Stop BEFORE recording the target's own type and values: the
			// caller needs what the PRECEDING specs of the same block
			// declared, not what the target itself declares.
			if vs == targetVs {
				fnd = true
				return false
			}

			if vs.Type != nil {
				oldTpe = vs.Type
			}

			if len(vs.Values) > 0 {
				oldVal = vs.Values
			}
		}

		return true
	})

	return oldTpe, oldVal
}

// parseExprTypeFromExpr deduces the underlying Go type from a value expression.
//
// It handles basic literals (INT, FLOAT, STRING, CHAR, IMAG), pre-declared
// identifiers (true/false, nil, iota), binary and unary operators, composite
// literals, function literals, parenthesized expressions, and native allocations
// (new, make). For complex expressions it delegates to parseExprCode.
// Parameters:
//   - ctx: the context for cancellation checks during type deduction.
//   - fs: the file path string associated with the expression.
//   - expr: the AST expression node from which to deduce the underlying
//     Go type. Can be a basic literal, identifier, operator, composite
//     literal, function literal, parenthesized expression, or allocation
//     call (new/make).
//
// Returns:
//   - audtps.CodeType: the deduced code type classification based on the
//     expression kind (e.g., EntryPrimitive for literals, EntryCustom for
//     identifiers).
//   - string: a human-readable string representation of the deduced type.
//   - bool: true if the type was successfully deduced; false if the
//     expression is nil or the type could not be determined.
func (o *mdl) parseExprTypeFromExpr(ctx context.Context, fs string, expr ast.Expr) (audtps.CodeType, string, bool) {
	if expr == nil {
		return audtps.EntryNone, "", false
	}

	switch t := expr.(type) {
	case *ast.BasicLit:
		// Basic literals (numbers, strings, characters, etc.)
		switch t.Kind {
		case token.INT:
			return audtps.EntryPrimitive, "int", true
		case token.FLOAT:
			return audtps.EntryPrimitive, "float64", true // Default for untyped floating-point numbers in Go
		case token.STRING:
			return audtps.EntryPrimitive, "string", true
		case token.CHAR:
			return audtps.EntryPrimitive, "rune", true
		case token.IMAG:
			return audtps.EntryPrimitive, "complex128", true
		}
	case *ast.Ident:
		// Pre-declared identifiers such as booleans (true/false) or nil
		if t.Name == "true" || t.Name == "false" {
			return audtps.EntryPrimitive, "bool", true
		}
		if t.Name == "nil" {
			return audtps.EntryPrimitive, "any", true
		}
		if t.Name == "iota" {
			return audtps.EntryPrimitive, "int", true
		}
		// If it is another identifier, we attempt to resolve it via parseExprCode
		return o.parseExprCode(ctx, fs, t)
	case *ast.BinaryExpr:
		// Binary expressions (e.g., iota + 1, x + y)
		return o.parseExprTypeFromExpr(ctx, fs, t.X)
	case *ast.CompositeLit:
		// Composite literals (e.g., []string{"a", "b"} or MyStruct{Field: 1})
		if t.Type != nil {
			return o.parseExprCode(ctx, fs, t.Type)
		}
	case *ast.UnaryExpr:
		// Unary expressions (ex: -3.14, !true)
		return o.parseExprTypeFromExpr(ctx, fs, t.X)
	case *ast.FuncLit:
		// Anonymous functions / closures (ex: var f = func() { ... })
		if t.Type != nil {
			return o.parseExprCode(ctx, fs, t.Type)
		}
	case *ast.ParenExpr:
		// Expressions in parentheses (e.g., (3.14))
		return o.parseExprTypeFromExpr(ctx, fs, t.X)
	case *ast.CallExpr:
		// Managing native allocations: new(T) and make(T, ...)
		if ident, ok := t.Fun.(*ast.Ident); ok {
			if ident.Name == "new" && len(t.Args) == 1 {
				// new(T) returns a pointer *T
				if tcd, tst, k := o.parseExprCode(ctx, fs, t.Args[0]); k {
					return tcd, "*" + tst, true
				}
			} else if ident.Name == "make" && len(t.Args) > 0 {
				// make(T, ...) returns T
				return o.parseExprCode(ctx, fs, t.Args[0])
			}
		}

		// Call of an anonymous function literal (IIFE, ex: var X = func() *T {...}()):
		// the resulting type is the single result type of the literal.
		if fl, k := t.Fun.(*ast.FuncLit); k && fl.Type != nil && fl.Type.Results != nil && len(fl.Type.Results.List) == 1 {
			return o.parseExprCode(ctx, fs, fl.Type.Results.List[0].Type)
		}

		// For any other function call (e.g. regexp.MustCompile(...)), parse the function expression as code
		return o.parseExprCode(ctx, fs, t.Fun)

	case *ast.SelectorExpr, *ast.IndexExpr, *ast.IndexListExpr:
		// Function calls, selectors, etc., from which the type can be extracted
		if sel, isSel := t.(*ast.SelectorExpr); isSel {
			// Same schema: exact resolution of the import path on the root
			// ident of sel.X via the type checker before the current
			// delegation (fallback unchanged below).
			if idt := o.resolveRootIdent(ctx, sel.X); idt != nil {
				if _, found := o.resolveImportPath(fs, idt); found {
					return o.parseExprCode(ctx, fs, t)
				}
			}
		}
		return o.parseExprCode(ctx, fs, t)
	}

	return audtps.EntryNone, "", false
}

// isTypeParam returns true if the identifier is a generic type parameter
// declared in the TypeParams clause of a TypeSpec or a generic FuncDecl.
// Parameters:
//   - afs: the parsed AST file node to search within for type parameter
//     declarations.
//   - idt: the identifier node to check. If its name matches a type
//     parameter declared in a TypeSpec's TypeParams or a FuncDecl's
//     Type.TypeParams, it is a generic type parameter.
//
// Returns:
//   - bool: true if the identifier is a generic type parameter declared
//     in a TypeParams clause of a TypeSpec or FuncDecl; false otherwise,
//     or if either argument is nil.
func (o *mdl) isTypeParam(afs *ast.File, idt *ast.Ident) bool {
	if afs == nil || idt == nil {
		return false
	}

	var found bool

	ast.Inspect(afs, func(n ast.Node) bool {
		if found {
			return false
		}

		switch t := n.(type) {
		case *ast.TypeSpec:
			if t.TypeParams != nil {
				for _, field := range t.TypeParams.List {
					for _, name := range field.Names {
						if name.Name == idt.Name {
							found = true
							return false
						}
					}
				}
			}
		case *ast.FuncDecl:
			if t.Type != nil && t.Type.TypeParams != nil {
				for _, field := range t.Type.TypeParams.List {
					for _, name := range field.Names {
						if name.Name == idt.Name {
							found = true
							return false
						}
					}
				}
			}
		}
		return true
	})

	return found
}

// parseExprFromImports resolves the type of an external selector expression
// by inspecting the Scope of imported packages.
//
// It extracts the package alias and element name from a SelectorExpr, locates
// the actual import path from the file's import list (handling aliases), verifies
// that the import belongs to the Go standard library (Goroot), then looks up the
// element in the type checker's Import list. If found, it dereferences pointers,
// slices, and arrays, and classifies the underlying type as struct, interface,
// primitive, or custom.
// Parameters:
//   - fs: the file path string associated with the expression, used to
//     look up the cached AST and its import list.
//   - expr: the AST expression to resolve. Must be a SelectorExpr with
//     an Ident receiver (e.g., ast.File, fmt.Stringer) to be resolved.
//
// Returns:
//   - audtps.CodeType: the classification of the resolved type (EntryStruct,
//     EntryInterface, EntryPrimitive, or EntryCustom) based on the underlying
//     type after dereferencing pointers, slices, and arrays.
//   - string: a human-readable string representation of the resolved type
//     in the form "packageAlias.elementName".
//   - bool: true if the type was successfully resolved from the import scope;
//     false if the expression is not a valid SelectorExpr, the import cannot
//     be located, or the element is not found in the import's scope.
func (o *mdl) parseExprFromImports(fs string, expr ast.Expr) (audtps.CodeType, string, bool) {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return audtps.EntryNone, "", false
	}

	idt, ok := sel.X.(*ast.Ident)
	if !ok {
		return audtps.EntryNone, "", false
	}

	pkgAlias := idt.Name     // Ex: "ast"
	elemName := sel.Sel.Name // Ex: "File" ou "Expr"

	ach := o.findAST(fs)
	if ach == nil || ach.k == nil || ach.k.Types == nil {
		return audtps.EntryNone, "", false
	}

	// Locate the actual import path: first attempt the exact resolution via
	// the type checker (resolveImportPath handles aliases by nature), then
	// fall back to the AST file import list (guessPkgName as last resort).
	var importPath string
	if ipp, found := o.resolveImportPath(fs, idt); found {
		importPath = ipp
	} else if ach.a != nil {
		for _, imp := range ach.a.Imports {
			pth := strings.Trim(imp.Path.Value, `"`)
			if (imp.Name != nil && imp.Name.Name == pkgAlias) || (imp.Name == nil && o.guessPkgName(pth) == pkgAlias) {
				importPath = pth
				break
			}
		}
	}

	if importPath == "" {
		return audtps.EntryNone, "", false
	}

	// Ensure strictly that it is a package from the standard library (GoRoot)
	if p, e := build.Default.Import(importPath, "", build.FindOnly); e != nil || !p.Goroot {
		return audtps.EntryNone, "", false
	}

	// Browse the packages imported by the type checker
	for _, impPkg := range ach.k.Types.Imports() {
		// importPath was resolved exactly (aliases included) from the file's
		// import list above: match by path only. Matching by Name() could
		// select a different package when an alias collides with the real
		// name of another import.
		if impPkg.Path() == importPath {
			// Search for the symbol within the scope of the external package
			if obj := impPkg.Scope().Lookup(elemName); obj != nil {
				curTyp := obj.Type()

				// Dereferencing pointers, slices, and arrays
				for {
					if ptr, k := curTyp.(*types.Pointer); k {
						curTyp = ptr.Elem()
						continue
					}
					if slc, k := curTyp.(*types.Slice); k {
						curTyp = slc.Elem()
						continue
					}
					if arr, k := curTyp.(*types.Array); k {
						curTyp = arr.Elem()
						continue
					}
					break
				}

				var cdt audtps.CodeType
				switch curTyp.Underlying().(type) {
				case *types.Struct:
					cdt = audtps.EntryStruct // ex: ast.File -> STRUCT
				case *types.Interface:
					cdt = audtps.EntryInterface // ex: ast.Node, ast.Expr -> INTERFACE
				case *types.Basic:
					cdt = audtps.EntryPrimitive
				default:
					cdt = audtps.EntryCustom
				}

				return cdt, pkgAlias + "." + elemName, true
			}
		}
	}

	return audtps.EntryNone, "", false
}

// getMethodValueEntry resolves a method value on a local variable (ex: m.setFunc)
// into its package entry, using the type checker's selection map.
//
// Only methods declared in packages registered in the manager (local + vendor)
// are resolved: methods on standard-library types (ex: ctx.Err(), r.Read() on
// io types) resolve to a GOROOT package that is never registered, so getPackage
// returns a nil package with the GoRoot flag set and the exclusion of the Go
// root SDK is preserved automatically (the flag is ignored here: a nil package
// already means skip).
// Parameters:
//   - fs: the file path string associated with the selector expression,
//     used to look up the cached AST and its type checker information.
//   - sel: the AST SelectorExpr node representing a method call on a
//     receiver (e.g., m.setFunc, obj.Method()). The selector contains
//     a receiver expression (X) and a method name (Sel).
//
// Returns:
//   - audent.Entry: the AST entry for the method's declaring package, or
//     nil if the method cannot be resolved. Resolution uses the type
//     checker's Selections map to find the method, then looks up the
//     declaring package in the manager. Methods on standard library types
//     return nil because GOROOT packages are not registered in the manager.
func (o *mdl) getMethodValueEntry(fs string, sel *ast.SelectorExpr) audent.Entry {
	ach := o.findAST(fs)
	if ach == nil || ach.k == nil || ach.k.TypesInfo == nil {
		return nil
	}

	seln, found := ach.k.TypesInfo.Selections[sel]
	if !found {
		return nil
	}

	fn, ok := seln.Obj().(*types.Func)
	if !ok || fn.Pkg() == nil {
		return nil
	}

	// With vendored modules, the type checker reports the canonical import
	// path (ex: "github.com/nabbar/auditor/pkg/data/id"), which matches the
	// vendor-prefixed-stripped registration made in parsePackage.
	var pkg audpkg.Package

	if pkg, _ = o.getPackage(fs, fn.Pkg().Path()); pkg == nil || pkg.IsEmpty() {
		return nil
	}

	if ent, er := o.findEntry(pkg.GetID(), fn.Name()); er != nil || ent == nil || ent.IsEmpty() {
		return nil
	} else {
		return ent
	}
}

// parseTypeOfInfo resolves the exact Go type of value expression through the
// type checker (types.Info.TypeOf), as a last-resort fallback when the syntactic
// analysis of parseExprCode / parseExprTypeFromExpr fails on valid code (e.g.,
// a conversion written as *(*T)(x), whose Fun is a ParenExpr absent from the
// parseExprCode switch).
//
// It looks up the cached AST for the file and delegates to TypesInfo.TypeOf on
// the expression: the type checker computes the type of the value expression
// itself, so the returned type is the exact one (e.g., "uintptr" for
// *(*uintptr)(x)), not the type of the conversion's type expression. The result
// is classified as EntryPrimitive when its string form matches the primitives
// map, EntryCustom otherwise.
//
// Parameters:
//   - fs: the file path string associated with the expression, used to look up
//     the cached AST and its type checker information (TypesInfo).
//   - expr: the AST value expression node whose type is resolved. If nil, or
//     if the file has no cached AST or no TypesInfo, resolution fails.
//
// Returns:
//   - audtps.CodeType: EntryPrimitive when the resolved type string is a known
//     primitive, EntryCustom otherwise; EntryNone when the type cannot be
//     resolved.
//   - string: the exact type string reported by the type checker (e.g.,
//     "uintptr", "sonic.GoSlice"), empty when resolution fails.
//   - bool: true if TypesInfo.TypeOf returned a non-nil type; false otherwise.
func (o *mdl) parseTypeOfInfo(fs string, expr ast.Expr) (audtps.CodeType, string, bool) {
	ach := o.findAST(fs)
	if ach == nil || ach.k == nil || ach.k.TypesInfo == nil || expr == nil {
		return audtps.EntryNone, "", false
	}

	if tp := ach.k.TypesInfo.TypeOf(expr); tp != nil {
		if primitives[tp.String()] {
			return audtps.EntryPrimitive, tp.String(), true
		}
		return audtps.EntryCustom, tp.String(), true
	}

	return audtps.EntryNone, "", false
}

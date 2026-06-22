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
	"strings"

	audent "github.com/nabbar/auditor/pkg/data/entry"
	audids "github.com/nabbar/auditor/pkg/data/id"
	audpkg "github.com/nabbar/auditor/pkg/data/pkg"
	audtps "github.com/nabbar/auditor/pkg/data/types"
)

// getDepend resolves the dependency entry for an imported package referenced in a
// selector expression (e.g., "fmt.Println").
//
// It extracts the package name from the selector, resolves the import path (handling
// aliases), locates the package in the AST manager, and returns the entry for the
// referenced function or type. If the import cannot be resolved, it returns nil.
//
// Dependencies on the Go standard library (GOROOT, including "builtin") are a
// normal case by design: the standard library is never registered in the manager.
// getPackage reports them through its boolean (GoRoot) return, and getDepend skips
// them with an Info log; the Error "Cannot find package for dependency" is reserved
// for packages genuinely absent from the base.
//
// Parameters:
//   - ctx: Context for cancellation and timeout management.
//   - fs: The file path containing the AST node.
//   - afs: The AST File providing import context.
//   - fun: The AST Selector expression representing the dependency to resolve.
//
// Returns:
//   - audent.Entry: The resolved dependency entry, or nil if resolution fails.
func (o *mdl) getDepend(ctx context.Context, fs string, afs *ast.File, fun *ast.SelectorExpr) audent.Entry {
	// extract name of package
	var (
		err error

		isr bool   // is Root Package
		pkc string // real name of package from depend (Ex: "fmt" from fmt.Println)
		ipp string // store full path of the import
		als string // store alias to update package registered

		pkg audpkg.Package
		ent audent.Entry
	)

	// extract real package name / alias from dependency selector
	if idt := o.resolveRootIdent(ctx, fun.X); idt != nil {
		pkc = idt.Name
	} else {
		return nil
	}

	// If the receiver is a function call (e.g., GetCobra().NewCommand),
	// resolution is delegated to the inner selector (GetCobra) instead of the
	// final member (NewCommand). This must run BEFORE the import lookup:
	// for a local chain the root identifier is a local function, not a
	// package, so the import loop below finds nothing and returns early.
	if cx, l := fun.X.(*ast.CallExpr); l {
		if in, k := cx.Fun.(*ast.SelectorExpr); k {
			return o.getDepend(ctx, fs, afs, in)
		}
	}

	// search complete import path and manage alias
	for _, imp := range afs.Imports {
		if ctx.Err() != nil {
			return nil
		}

		var pth string

		if imp.Name != nil && imp.Name.Name == "_" {
			continue // blank import: never referenced
		}

		if imp.Path != nil && imp.Path.Value != "" {
			pth = strings.Trim(imp.Path.Value, `"`)
		}

		if len(pth) < 1 || pth == "C" {
			// cgo: pseudo-package, no resolution possible
			continue
		}

		// if import has alias (ex: import log "github.com/sirupsen/logrus")
		if imp.Name != nil && imp.Name.Name == pkc {
			ipp = pth
			als = pkc
			break
		}

		// import is standard (ex: import "net/http")
		if imp.Name == nil {
			if o.guessPkgName(pth) == pkc {
				ipp = pth
				break
			}
		}
	}

	// E2: when the type checker resolves the root ident exactly, its import
	// path is the real one and takes precedence over the path guessed by the
	// loop above (aliases included). The loop remains the fallback when
	// TypesInfo is unavailable and still records the local alias for
	// pkg.AddAlias (informational).
	if rid := o.resolveRootIdent(ctx, fun.X); rid != nil {
		if pth, found := o.resolveImportPath(fs, rid); found {
			ipp = pth
		}
	}

	if len(ipp) < 1 {
		o.u.Info("[getDepend][File %s] no import found for dependency %s", fs, pkc)
		// ipp not found so, no a package
		return nil
	}

	// Try to retrieve the package or module for the resolved import path
	if pkg, isr = o.getPackage(fs, ipp); isr {
		// cannot add package or module
		o.u.Info("[getDepend][File %s] Skip GoRoot dependencies %s", fs, ipp)
		return nil
	} else if pkg == nil || pkg.IsEmpty() {
		// cannot add package or module
		o.u.Error("[getDepend][File %s] Cannot find package for dependency %s", fs, ipp)
		return nil
	}

	if len(als) > 0 {
		pkg.AddAlias(als)
		o.u.Info("[getDepend][File %s] Add/Update package %s for dependency", fs, pkg.GetFullPath())
		o.a.PkgAdd(pkg)
	}

	if ctx.Err() != nil {
		return nil
	}

	// add or retrieve entry
	// func name = fun.Sel.Name, Ex: "Println"
	o.u.Info("[getDepend][File %s] Find entry %s for dependencies", fs, fun.Sel.Name)

	if ent, err = o.findEntry(pkg.GetID(), fun.Sel.Name); err != nil {
		o.u.Info("[getDepend][File %s] No entry '%s' in package %s (best-effort skip)", fs, fun.Sel.Name, pkg.GetFullPath())
		return nil
	}

	if ent == nil || ent.IsEmpty() {
		o.u.Info("[getDepend][File %s] No entry '%s' in package %s (best-effort skip)", fs, fun.Sel.Name, pkg.GetFullPath())
		return nil
	}

	return ent
}

// getPackage looks up a package by its full import path from the managed collection.
//
// It validates that the import path is non-empty, then checks whether the path
// refers to the Go standard library (GOROOT) via build.Default.Import. Such paths
// are skipped as a normal case (the standard library is never registered in the
// manager) and reported through the boolean return. A failed build.Default.Import
// only means the path is not a standard library package: an ErrorStack is logged
// and resolution continues with findPkg. The package is then located with findPkg
// and PkgGet; if it is not found or is empty, nil is returned and an Error is
// logged. This function does not create packages; it only retrieves an
// already-registered package.
//
// Parameters:
//   - fs: The file path containing the AST node, used for logging.
//   - pth: The full import path for the package.
//
// Returns:
//   - audpkg.Package: The package instance if found, or nil if not found or if
//     the path refers to a standard library package.
//   - bool: true when the path was classified as GoRoot (standard library,
//     including "builtin") and skipped as a normal case: the caller must then
//     treat the skip as Info, not Error. false in every other case, including
//     when the package is genuinely missing (Error case).
func (o *mdl) getPackage(fs string, pth string) (audpkg.Package, bool) {
	if len(pth) < 1 {
		return nil, false
	}

	// Attempt to resolve the import path using Go's build package
	if p, e := build.Default.Import(pth, "", build.FindOnly); e != nil {
		o.u.ErrorStack(fmt.Sprintf("[getPackage][File %s] identify root package trigger error for %s", fs, pth), e)
	} else if p.Goroot {
		o.u.Info("[getPackage][File %s] Skip GoRoot dependencies: %s", fs, pth)
		return nil, true
	}

	var (
		pid audids.ID
		pkg audpkg.Package
	)

	if _, pid, pth = o.findPkg(pth); pid < 1 {
		o.u.Error("[getPackage][File %s] Cannot find package for dependency : %s", fs, pth)
		return nil, false
	}

	if pkg = o.a.PkgGet(pid); pkg == nil || pkg.IsEmpty() {
		o.u.Error("[getPackage][File %s] Cannot find package for dependency : %s", fs, pth)
		return nil, false
	}

	o.u.Info("[getPackage][File %s] Find package '%s' (id %d) for dependency '%s'", fs, pkg.GetFullPath(), pkg.GetID(), pth)
	return pkg, false
}

// resolveRootIdent recursively traverses AST expressions to extract the base identifier.
//
// It handles complex selector chains (e.g., "obj.subObj.Method()" or "obj.Get().Method()")
// by recursively following the expression tree until it reaches the root identifier.
// This is used to resolve the root package name in selector expressions for dependency
// tracking.
//
// Parameters:
//   - ctx: Context for cancellation management.
//   - expr: The AST expression to traverse.
//
// Returns:
//   - *ast.Ident: The base identifier, or nil if not found.
func (o *mdl) resolveRootIdent(ctx context.Context, expr ast.Expr) *ast.Ident {
	switch t := expr.(type) {
	case *ast.Ident:
		return t
	case *ast.SelectorExpr:
		return o.resolveRootIdent(ctx, t.X)
	case *ast.CallExpr:
		return o.resolveRootIdent(ctx, t.Fun)
	case *ast.IndexExpr:
		return o.resolveRootIdent(ctx, t.X)
	case *ast.TypeAssertExpr:
		return o.resolveRootIdent(ctx, t.X)
	case *ast.StarExpr:
		return o.resolveRootIdent(ctx, t.X)
	case *ast.ParenExpr:
		return o.resolveRootIdent(ctx, t.X)
	case *ast.IndexListExpr:
		return o.resolveRootIdent(ctx, t.X)
	default:
		return nil
	}
}

// guessPkgName infers the Go package name from a full import path by applying a series
// of heuristics that account for Go versioning and naming conventions.
//
// The function splits the import path by "/" and starts from the last segment. It then
// applies the following corrections in order:
//
//   - Versioned module directories: when the last segment matches the pattern "/v<digit>"
//     (e.g., "github.com/go-redis/redis/v8"), the segment is replaced with the second-to-last
//     segment so that "v8" is skipped and "redis" is returned.
//   - gopkg.in versioning: when the segment contains a ".v<digits>" suffix
//     (e.g., "gopkg.in/yaml.v2", "gopkg.in/check.v1"), the suffix is stripped so that
//     "yaml" is returned.
//   - "go-" prefix: common in Go library module names
//     (e.g., "go-sqlite3", "go-redis"), stripped so that "sqlite3" or "redis" is returned.
//   - "-go" suffix: common in Go library module names
//     (e.g., "amqp-go", "mongo-go"), stripped so that "amqp" or "mongo" is returned.
//
// Parameters:
//   - pth: The full import path for the package (e.g., "github.com/go-redis/redis/v8",
//     "gopkg.in/yaml.v2").
//
// Returns:
//   - string: The inferred package name after all versioning and convention heuristics
//     have been applied. An empty string is returned if the path is empty or contains
//     no valid segments.
func (o *mdl) guessPkgName(pth string) string {
	prt := strings.Split(pth, "/")
	if len(prt) == 0 || (len(prt) == 1 && prt[0] == "") {
		return ""
	}

	chk := prt[len(prt)-1]

	// 1. Handle versioned directories (e.g., github.com/go-redis/redis/v8)
	if len(chk) >= 2 && chk[0] == 'v' && chk[1] >= '0' && chk[1] <= '9' && len(prt) > 1 {
		chk = prt[len(prt)-2]
	}

	// 2. Handle versioned package names (e.g., gopkg.in/yaml.v2)
	if idx := strings.LastIndex(chk, ".v"); idx > 0 {
		isVersion := true
		// Verify that everything after ".v" is numeric
		for i := idx + 2; i < len(chk); i++ {
			if chk[i] < '0' || chk[i] > '9' {
				isVersion = false
				break
			}
		}
		if isVersion {
			chk = chk[:idx] // keep only "yaml"
		}
	}

	// 3. Clean up common GitHub prefixes and suffixes ("go-" prefix, "-go" suffix)
	chk = strings.TrimPrefix(chk, "go-")
	chk = strings.TrimSuffix(chk, "-go")

	return chk
}

// getLocDepend resolves local dependencies for function calls within the same package.
//
// It analyzes local function calls (e.g., "MyFunction()") and method calls on receivers
// (e.g., "o.getFileName()") to locate the corresponding entry in the package. It skips
// built-in functions and primitives. For composite literals, pointers, and call
// expressions, it recurses to resolve the underlying type.
//
// Parameters:
//   - ctx: Context for cancellation management.
//   - fs: The file path containing the AST node.
//   - pki: The package identifier for context association.
//   - exp: The AST expression representing the local dependency to resolve.
//
// Returns:
//   - audent.Entry: The resolved local dependency entry, or nil if resolution fails.
func (o *mdl) getLocDepend(ctx context.Context, fs string, pki audids.ID, exp ast.Expr) audent.Entry {
	var (
		err error
		ent audent.Entry
		mtd string
	)

	switch t := exp.(type) {
	case *ast.Ident:
		mtd = t.Name

		// Skip built-in functions and primitives as they don't require dependency tracking
		if primitives[mtd] || builtins[mtd] {
			return nil
		}

		// Ignore whether the identifier is a local variable or a parameter (e.g., closure 'f')
		if t.Obj != nil && t.Obj.Kind == ast.Var {
			return nil
		}
	case *ast.SelectorExpr:
		// Handle method calls on a receiver (e.g., o.getFileName()) or local qualified references
		mtd = t.Sel.Name

	case *ast.CallExpr:
		// Analyze the function or method being called in the call expression
		return o.getLocDepend(ctx, fs, pki, t.Fun)

	case *ast.CompositeLit:
		// Handle the direct instantiation of local structures (e.g., MyStruct{...})
		if t.Type != nil {
			return o.getLocDepend(ctx, fs, pki, t.Type)
		}

		return nil

	case *ast.StarExpr:
		// Managing pointers to local types (e.g., *MyStruct)
		return o.getLocDepend(ctx, fs, pki, t.X)
	default:
		return nil
	}

	if len(mtd) < 1 {
		return nil
	}

	o.u.Info("[getLocDepend][File %s] Find entry %s for local dependency", fs, mtd)

	if ent, err = o.findEntry(pki, mtd); err != nil {
		o.u.Info("[getLocDepend][File %s] No local entry '%s' (best-effort skip)", fs, mtd)
		return nil
	}

	if ent == nil || ent.IsEmpty() {
		o.u.Info("[getLocDepend][File %s] No local entry '%s' (best-effort skip)", fs, mtd)
		return nil
	}

	return ent
}

// resolveBaseTypeExpr removes type modifiers (pointers, slices, ellipsis, channels, parens)
// to extract the core type expression (SelectorExpr, Ident, MapType, etc.).
//
// It recursively strips away type modifiers such as pointers (*), slices ([]),
// ellipsis (...), channels (<-), and parentheses () to isolate the fundamental
// type expression.
//
// Parameters:
//   - expr: The AST expression representing a type, which may include modifiers.
//
// Returns:
//   - ast.Expr: The core type expression after removing all modifiers.
func (o *mdl) resolveBaseTypeExpr(expr ast.Expr) ast.Expr {
	if expr == nil {
		return nil
	}

	for {
		switch t := expr.(type) {
		case *ast.StarExpr:
			expr = t.X
		case *ast.ArrayType:
			expr = t.Elt
		case *ast.Ellipsis:
			expr = t.Elt
		case *ast.ChanType:
			expr = t.Value
		case *ast.ParenExpr:
			expr = t.X
		default:
			return expr
		}
	}
}

// getLocTypeDepend resolves a local type identifier, inspecting its declaration
// to assign a precise CodeType (struct, interface, etc.) instead of EntryNone.
//
// It examines the AST TypeSpec declaration directly to classify the type accurately.
// It skips built-in types, primitives, and generic type parameters. If the type
// cannot be determined from the TypeSpec, it falls back to parseExprCode.
//
// Parameters:
//   - ctx: Context for cancellation management.
//   - fs: The file path containing the AST node.
//   - pki: The package identifier for context association.
//   - idt: The AST Identifier representing a local type.
//
// Returns:
//   - audent.Entry: The resolved local type dependency entry, or nil if resolution fails.
func (o *mdl) getLocTypeDepend(ctx context.Context, fs string, pki audids.ID, idt *ast.Ident) audent.Entry {
	// Skip built-in types and primitives as they don't require dependency tracking
	if idt == nil || primitives[idt.Name] || builtins[idt.Name] {
		return nil
	}

	// Skip generic type parameters (e.g., [M any] on mdl[M] or associated methods)
	if c := o.findAST(fs); c != nil && c.a != nil {
		if o.isTypeParam(c.a, idt) {
			o.u.InfoData("[getLocTypeDepend][File %s] Skip generic type entry %s for local type dependency", fs, idt.Name)
			return nil
		}
	}

	var (
		err error
		ent audent.Entry
		tcd audtps.CodeType // default is EntryNone
		tps string
	)

	// 1. Try to identify exactly local type from AST TypeSpec declaration
	if idt.Obj != nil && idt.Obj.Kind == ast.Typ {
		if ts, ok := idt.Obj.Decl.(*ast.TypeSpec); ok && ts.Type != nil {
			tcd, tps, _ = o.parseExprCode(ctx, fs, ts.Type)
		}
	}

	// 2. If type still not defined, try a direct expression analysis
	if tcd == audtps.EntryNone {
		if c, s, ok := o.parseExprCode(ctx, fs, idt); ok && c != audtps.EntryNone {
			tcd = c
			tps = s
		}
	}

	o.u.Info("[getLocTypeDepend][File %s] Find entry %s for local type dependency (code type: %s - %s)", fs, idt.Name, tcd.String(), tps)

	if ent, err = o.findEntry(pki, idt.Name); err != nil {
		o.u.Info("[getLocTypeDepend][File %s] No local type entry '%s' (best-effort skip)", fs, idt.Name)
		return nil
	}

	if ent == nil || ent.IsEmpty() {
		o.u.Info("[getLocTypeDepend][File %s] No local type entry '%s' (best-effort skip)", fs, idt.Name)
		return nil
	}

	return ent
}

// getTypeDepend resolves and returns a slice of dependency entries associated with
// a parameter or return type expression.
//
// It first strips type modifiers via resolveBaseTypeExpr, then dispatches by type:
// external dependencies (SelectorExpr) are resolved via getDepend; local dependencies
// (Ident) via getLocTypeDepend; composite types (MapType, IndexExpr, IndexListExpr,
// CompositeLit, UnaryExpr, BinaryExpr, CallExpr, FuncLit)
// collect entries from all sub-expressions; FuncType, StructType, and InterfaceType
// recurse into their fields or methods. It returns nil
// for a nil or unhandled expression; primitives, builtins, and unresolved identifiers
// yield a single-entry slice containing nil, which callers must skip (getParams and
// the upd* handlers already filter such entries).
//
// Parameters:
//   - ctx: Context for cancellation management.
//   - fs: The file path containing the AST node.
//   - afs: The AST File providing import context.
//   - pki: The package identifier for context association.
//   - expr: The AST expression representing a type specification.
//
// Returns:
//   - []audent.Entry: A slice of resolved dependency entries, or nil if unresolvable.
func (o *mdl) getTypeDepend(ctx context.Context, fs string, afs *ast.File, pki audids.ID, expr ast.Expr) []audent.Entry {
	if expr == nil {
		return nil
	}

	baseExpr := o.resolveBaseTypeExpr(expr)
	if baseExpr == nil {
		return nil
	}

	switch t := baseExpr.(type) {
	case *ast.SelectorExpr:
		// External dependency (ex: http.Request, context.Context)
		return []audent.Entry{o.getDepend(ctx, fs, afs, t)}

	case *ast.Ident:
		// Local dependency (ex: MyStruct, MyInterface)
		return []audent.Entry{o.getLocTypeDepend(ctx, fs, pki, t)}

	case *ast.FuncType:
		// Function type (ex: func(MyType) error): dependencies carried by
		// every input and output parameter type.
		var res = make([]audent.Entry, 0)
		if t.Params != nil {
			for _, f := range t.Params.List {
				if ent := o.getTypeDepend(ctx, fs, afs, pki, f.Type); ent != nil {
					res = append(res, ent...)
				}
			}
		}
		if t.Results != nil {
			for _, f := range t.Results.List {
				if ent := o.getTypeDepend(ctx, fs, afs, pki, f.Type); ent != nil {
					res = append(res, ent...)
				}
			}
		}
		return res

	case *ast.StructType:
		// Inline anonymous struct (ex: struct{ A MyType }): dependencies
		// carried by every field type.
		var res = make([]audent.Entry, 0)
		if t.Fields != nil {
			for _, f := range t.Fields.List {
				if ent := o.getTypeDepend(ctx, fs, afs, pki, f.Type); ent != nil {
					res = append(res, ent...)
				}
			}
		}
		return res

	case *ast.InterfaceType:
		// Inline anonymous interface (ex: interface{ M(MyType) }): dependencies
		// carried by every method signature and embedded type.
		var res = make([]audent.Entry, 0)
		if t.Methods != nil {
			for _, m := range t.Methods.List {
				if ent := o.getTypeDepend(ctx, fs, afs, pki, m.Type); ent != nil {
					res = append(res, ent...)
				}
			}
		}
		return res

	case *ast.CompositeLit:
		// Composite literal (ex: var x = MyStruct{...}): dependency on the
		// instantiated type.
		return o.getTypeDepend(ctx, fs, afs, pki, t.Type)

	case *ast.UnaryExpr:
		// Unary expression (ex: var x = &MyStruct{...}): not stripped by
		// resolveBaseTypeExpr, recurse on the operand.
		return o.getTypeDepend(ctx, fs, afs, pki, t.X)

	case *ast.BinaryExpr:
		// Binary expression (ex: const c = a + pkg.K): dependencies of both
		// operands (a local entry, pkg.K an external one).
		var res = make([]audent.Entry, 0)
		if ent := o.getTypeDepend(ctx, fs, afs, pki, t.X); ent != nil {
			res = append(res, ent...)
		}
		if ent := o.getTypeDepend(ctx, fs, afs, pki, t.Y); ent != nil {
			res = append(res, ent...)
		}
		return res

	case *ast.MapType:
		var res = make([]audent.Entry, 0)
		// For map, try to identify and find value type and after key type if value is not a dependency
		if ent := o.getTypeDepend(ctx, fs, afs, pki, t.Key); ent != nil {
			res = append(res, ent...)
		} else {
			o.u.InfoData(fmt.Sprintf("[getTypeDepend][File %s] Skip nil entry map key for type dependency", fs), expr, fmt.Errorf("empty entry"))
		}
		if ent := o.getTypeDepend(ctx, fs, afs, pki, t.Value); ent != nil {
			res = append(res, ent...)
		} else {
			o.u.InfoData(fmt.Sprintf("[getTypeDepend][File %s] Skip nil entry map value for type dependency", fs), expr, fmt.Errorf("empty entry"))
		}
		return res

	case *ast.IndexExpr:
		// Extract dependencies from base type AND generic argument
		var res = make([]audent.Entry, 0)
		if ent := o.getTypeDepend(ctx, fs, afs, pki, t.X); ent != nil {
			res = append(res, ent...)
		} else {
			o.u.InfoData(fmt.Sprintf("[getTypeDepend][File %s] Skip nil entry expression for type dependency", fs), expr, fmt.Errorf("empty entry"))
		}
		if ent := o.getTypeDepend(ctx, fs, afs, pki, t.Index); ent != nil {
			res = append(res, ent...)
		} else {
			o.u.InfoData(fmt.Sprintf("[getTypeDepend][File %s] Skip nil entry index for type dependency", fs), expr, fmt.Errorf("empty entry"))
		}
		return res

	case *ast.IndexListExpr:
		// Extract dependencies from base type AND all generic arguments
		var res = make([]audent.Entry, 0)
		if ent := o.getTypeDepend(ctx, fs, afs, pki, t.X); ent != nil {
			res = append(res, ent...)
		} else {
			o.u.InfoData(fmt.Sprintf("[getTypeDepend][File %s] Skip nil entry list expression for type dependency", fs), expr, fmt.Errorf("empty entry"))
		}
		for _, idx := range t.Indices {
			if ent := o.getTypeDepend(ctx, fs, afs, pki, idx); ent != nil {
				res = append(res, ent...)
			} else {
				o.u.InfoData(fmt.Sprintf("[getTypeDepend][File %s] Skip nil entry list indices for type dependency", fs), expr, fmt.Errorf("empty entry"))
			}
		}
		return res

	case *ast.CallExpr:
		// Call of a function/literal (ex: var x = func() *T {...}()):
		// deps carried by the called function's signature.
		return o.getTypeDepend(ctx, fs, afs, pki, t.Fun)

	case *ast.FuncLit:
		// Function literal: deps carried by its signature (params/results).
		return o.getTypeDepend(ctx, fs, afs, pki, t.Type)

	default:
		return nil
	}
}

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
	"maps"
	"slices"
	"strings"

	audent "github.com/nabbar/auditor/pkg/data/entry"
	audids "github.com/nabbar/auditor/pkg/data/id"
	audprm "github.com/nabbar/auditor/pkg/data/params"
	audtps "github.com/nabbar/auditor/pkg/data/types"
)

// setFunc creates or merges a function entry for a *ast.FuncDecl node.
//
// It validates the FuncDecl, skips anonymous functions and blank identifiers, then
// retrieves the source code (including documentation comments) and creates an entry
// with EntryFunction as the code type. The type string is left empty; parameter types,
// return types, and dependencies are populated later by updFunc.
//
// Parameters:
//   - ctx: Context for cancellation and timeout management.
//   - pkg: The package identifier containing this function.
//   - fs: The file path containing the function declaration.
//   - afs: The AST File providing source-code context.
//   - node: The AST Node expected to be *ast.FuncDecl.
func (o *mdl) setFunc(ctx context.Context, pkg audids.ID, fs string, afs *ast.File, node ast.Node) {
	var (
		err error
		cnt []byte
		ent audent.Entry

		ok bool
		tf *ast.FuncDecl
	)

	// Type-assert the node to *ast.FuncDecl. Validate that the function declaration
	// is not nil, has a non-nil name, and has a non-nil type signature.
	if tf, ok = node.(*ast.FuncDecl); !ok || tf == nil || tf.Name == nil || tf.Type == nil {
		err = errors.New("invalid AST function declaration")
		o.u.ErrorStack("[setFunc] trigger error", err)
		return
	}

	// Ignore anonymous functions and blank identifiers (_).
	// Anonymous functions have no name and cannot be tracked as entries.
	// Blank identifiers are not valid function names.
	if len(tf.Name.Name) < 1 || tf.Name.Name == "_" {
		return
	}

	// Validate that a non-zero package identifier is provided.
	if pkg == 0 {
		err = errors.New("invalid nil package")
		o.u.ErrorStack("[setFunc] trigger error", err)
		return
	}

	o.u.Info("[setFunc][File %s][Function %s] Setting entry function", fs, tf.Name.Name)

	// Retrieve the raw source code for the FuncDecl node from the file.
	// This includes the function signature, body, and any associated documentation comments.
	if cnt, err = o.getSrc(ctx, fs, afs, tf); err != nil {
		err = fmt.Errorf("cannot retrieve content of file %s: %v", fs, err)
		o.u.ErrorStack("[setFunc] trigger error on retrieve source code", err)
		return
	}

	if len(cnt) < 1 {
		o.u.Warning("[setFunc] source code is empty")
	}

	// Create a new entry or merge with an existing one for this function.
	// The type string is empty at this stage; parameter/return types are populated by updFunc.
	if ent = o.a.EntNewOrMerge(pkg, tf.Name.Name, "", audtps.EntryFunction, Lang, cnt); ent == nil || ent.IsEmpty() {
		err = fmt.Errorf("invalid function %s in file %s", tf.Name.Name, fs)
		o.u.ErrorStack("[setFunc] trigger error on creating/updating entry", err)
		return
	}

	// Mark the entry as successfully parsed.
	ent.SetStatusParsed()
	ent.UnSetStatusOutdated()
	ent.UnSetStatusVendor()

	// Add the entry to the package collection and log the result.
	o.a.EntAdd(ent)
	o.u.Info("[setFunc][File %s][Function %s] Entry added '%s' (id: %d) / Package '%s' (id %d) / Module '%s' (id: %d)", fs, tf.Name.Name, ent.GetFullPath(), ent.GetID(), ent.GetPkg().GetFullPath(), ent.GetPkgId(), ent.GetPkg().GetMod().GetMod(), ent.GetPkg().GetModId())
}

// updFunc updates an existing function entry by populating parameter types, return
// types, and dependency information from the *ast.FuncDecl node.
//
// It finds the existing entry created by setFunc, then processes input and output
// parameters via getParams to extract types and create parameter objects. It then
// uses ast.Inspect to recursively traverse the function body and identify call
// dependencies:
//   - *ast.SelectorExpr nodes (e.g., "fmt.Println" in "fmt.Println()") resolve
//     external package and function entries via getDepend.
//   - *ast.CallExpr nodes (e.g., "localFunc()" or "pkg.Func()") resolve local
//     function entries via getLocDepend. When CallExpr.Fun is a SelectorExpr,
//     both branches execute, but the deduplication map prevents duplicates.
//   - *ast.CompositeLit nodes resolve the type expression for dependencies.
//   - *ast.ValueSpec and *ast.FuncType nodes resolve all dependencies carried
//     by the declared type.
//
// Dependencies are deduplicated by entry identifier. Vendor dependencies have
// their outdated status cleared to indicate they are actively used.
//
// Parameters:
//   - ctx: Context for cancellation and timeout management.
//   - pkg: The package identifier containing this function.
//   - fs: The file path containing the function declaration.
//   - afs: The AST File providing source-code context.
//   - node: The AST Node expected to be *ast.FuncDecl.
func (o *mdl) updFunc(ctx context.Context, pkg audids.ID, fs string, afs *ast.File, node ast.Node) {
	var (
		err error
		dep = make(map[audids.ID]bool)
		ent audent.Entry

		ok bool
		tf *ast.FuncDecl

		rc = make(map[string]string)
		lp map[int]audprm.Params
		fd func(et audent.Entry)
	)

	// Type-assert the node to *ast.FuncDecl. Validate that the function declaration
	// is not nil, has a non-nil name, and has a non-nil type signature.
	if tf, ok = node.(*ast.FuncDecl); !ok || tf == nil || tf.Name == nil || tf.Type == nil {
		err = errors.New("invalid AST function declaration")
		o.u.ErrorStack("[updFunc] trigger error", err)
		return
	}

	// Ignore anonymous functions and blank identifiers (_).
	if len(tf.Name.Name) < 1 || tf.Name.Name == "_" {
		return
	}

	// Validate that a non-zero package identifier is provided.
	if pkg == 0 {
		err = errors.New("invalid nil package")
		o.u.ErrorStack("[updFunc] trigger error", err)
		return
	}

	// Find the existing entry by package ID and function name.
	// If the entry does not exist, log an error and return.
	if ent, err = o.findEntry(pkg, tf.Name.Name); err != nil {
		o.u.ErrorStack("[updFunc] trigger error on find entry", err)
		return
	} else if ent == nil || ent.IsEmpty() {
		err = fmt.Errorf("cannot find function entry %s for package %d", tf.Name.Name, pkg)
		o.u.ErrorStack("[updFunc] trigger error on finding entry", err)
		return
	}

	o.u.Info("[updFunc][File %s][Function %s][Entry %s (id: %d)] Updating entry function", fs, tf.Name.Name, ent.GetFullPath(), ent.GetID())

	for _, d := range ent.GetDependIds() {
		if d > 0 {
			dep[d] = true
		}
	}

	fd = func(et audent.Entry) {
		if et == nil || et.IsEmpty() {
			return
		}

		id := et.GetID()
		fn := et.GetFullPath()
		vd := et.IsVendor()

		if id < 1 {
			o.u.ErrorStackData(fmt.Sprintf("[updFunc][File %s][Function %s][Entry %s (id: %d)] trigger error on getting type dependencies", fs, tf.Name.Name, ent.GetFullPath(), ent.GetID()), et, errors.New("empty ID for entry"))
			return
		}

		if dep[id] {
			return
		}

		dep[id] = true

		if vd {
			o.a.UnSetStatusOutdated(id)
		}

		o.u.Info("[updFunc][File %s][Function %s][Entry %s (id: %d)] Adding dependency %s (id: %d)", fs, tf.Name.Name, ent.GetFullPath(), ent.GetID(), fn, id)
	}

	// Check and update the entry's type. Ensure it is set to EntryFunction with
	// an empty type string (functions do not have a type string like types do).
	if c, s := ent.GetType(); c != audtps.EntryFunction || s != "" {
		ent.SetType(audtps.EntryFunction, "")
	}

	o.getRCVFunc(pkg, fs, tf, rc, dep, ent)
	lp = make(map[int]audprm.Params)

	//Process input parameters from the function signature.
	// For each parameter, extract types, create parameter objects, and track dependencies.
	if tf.Type.Params != nil {
		for _, p := range tf.Type.Params.List {
			pr, dp, er := o.getParams(ctx, pkg, fs, afs, tf.Name.Name, p)

			if er != nil {
				o.u.ErrorStack(fmt.Sprintf("[updFunc][File %s][Function %s][Entry %s (id: %d)] trigger error on getting input params", fs, tf.Name.Name, ent.GetFullPath(), ent.GetID()), er)
				lp[len(lp)] = nil
				continue
			}

			// Add the extracted parameters as inputs to the function entry.
			for _, k := range slices.Sorted(maps.Keys(pr)) {
				o.u.Info("[updFunc][File %s][Function %s][Entry %s (id: %d)] Adding input param %d => %s", fs, tf.Name.Name, ent.GetFullPath(), ent.GetID(), k, pr[k].String())
				lp[len(lp)] = pr[k]
			}

			// Add dependencies from parameter types (e.g., imported types used as parameters).
			for _, et := range dp {
				fd(et)
			}
		}
	}

	if len(lp) > 0 {
		ent.SetInputs(lp)
	}

	lp = make(map[int]audprm.Params)

	// Process output (return) parameters from the function signature.
	// Similar to input parameters, extract types and track dependencies.
	if tf.Type.Results != nil {
		for _, p := range tf.Type.Results.List {
			pr, dp, er := o.getParams(ctx, pkg, fs, afs, tf.Name.Name, p)

			if er != nil {
				o.u.ErrorStack(fmt.Sprintf("[updFunc][File %s][Function %s][Entry %s (id: %d)] trigger error on getting result params", fs, tf.Name.Name, ent.GetFullPath(), ent.GetID()), er)
				lp[len(lp)] = nil
				continue
			}

			for _, k := range slices.Sorted(maps.Keys(pr)) {
				o.u.Info("[updFunc][File %s][Function %s][Entry %s (id: %d)] Adding output result %d => %s", fs, tf.Name.Name, ent.GetFullPath(), ent.GetID(), k, pr[k].String())
				lp[len(lp)] = pr[k]
			}

			for _, et := range dp {
				fd(et)
			}
		}
	}

	if len(lp) > 0 {
		ent.SetOutputs(lp)
	}

	// Use ast.Inspect to recursively traverse all AST nodes within the function body.
	// Five kinds of nodes are matched to resolve dependencies:
	//   - *ast.SelectorExpr: e.g., the "fmt.Println" selection expression part of a
	//     call like "fmt.Println()"; resolves external package and function entries
	//     via getDepend.
	//   - *ast.CallExpr: e.g., local function calls like "myFunc()" or call expressions
	//     with an unqualified receiver; resolves local entries within the same package
	//     context via getLocDepend. When CallExpr's Fun is a SelectorExpr, both cases
	//     will execute for the same call, but the deduplication map prevents duplicates.
	//   - *ast.CompositeLit, *ast.ValueSpec and *ast.FuncType nodes resolve the
	//     dependencies carried by their type expression.
	// Context cancellation is checked at each visited node for graceful shutdown.
	if tf.Body != nil {
		ast.Inspect(tf.Body, func(n ast.Node) bool {
			if ctx.Err() != nil {
				return false
			}

			var (
				et  audent.Entry
				xpr ast.Expr
				rti *ast.Ident
				rtn string
			)

			// addDep centralizes dependency addition (dedup, vendor status, logging)
			// for both single-entry paths and multi-dependency paths
			// (ValueSpec / FuncType via getTypeDepend).

			switch t := n.(type) {
			case *ast.CallExpr:
				xpr = t.Fun
			case *ast.SelectorExpr:
				xpr = t
			case *ast.CompositeLit:
				xpr = t.Type
			case *ast.ValueSpec:
				// Local declaration (e.g., var x MyType, var h func(a MyType) error,
				// var s struct{ A MyType }): resolve ALL dependencies carried by the
				// declared type, then continue descending to the initializers (visited
				// as their own CallExpr/CompositeLit nodes).
				if t.Type != nil {
					for _, et = range o.getTypeDepend(ctx, fs, afs, pkg, t.Type) {
						fd(et)
					}
				}
				return true
			case *ast.FuncType:
				// Signature of an assigned closure (e.g., xxx = func(a MyType) error {...})
				// or inline func type: dependencies carried by the types of the
				// params/results, then continue descending into the closure body.
				for _, et = range o.getTypeDepend(ctx, fs, afs, pkg, t) {
					fd(et)
				}
				return true
			default:
				return true
			}

			et = nil

			if xpr == nil {
				return true
			}

			// extract the root identifier from the expression via resolveRootIdent
			if rti = o.resolveRootIdent(ctx, xpr); rti == nil {
				return true
			}

			// Ignore built-in functions and primitives
			if rtn = rti.Name; primitives[rtn] || builtins[rtn] {
				return true
			}

			// Check if this is a local receiver (e.g., o.MyMethod())
			for rn, rt := range rc {
				if rtn == rn {
					// Method call on the receiver (e.g., o.unmarshallObj()):
					// the method is an entry of the package → resolve it
					// via the type checker. A stdlib method (e.g., o.mx.RLock())
					// returns nil: PkgSearch never finds GoRoot packages.
					if sel, k := xpr.(*ast.SelectorExpr); k {
						et = o.getMethodValueEntry(fs, sel)
					}

					// Otherwise (field access e.g., o.pk, field selection
					// = *types.Var, or untraceable method): fall back to
					// the receiver struct entry, which carries its fields.
					if et == nil {
						if st, er := o.findEntry(pkg, rt); er == nil && st != nil && !st.IsEmpty() {
							et = st
						}
					}
					break
				}
			}

			// Check if this is an imported external package (e.g., fmt.Println(), context.Background())
			if et == nil {
				for _, imp := range afs.Imports {
					pth := strings.Trim(imp.Path.Value, `"`)
					if (imp.Name != nil && imp.Name.Name == rtn) || (imp.Name == nil && o.guessPkgName(pth) == rtn) {
						// This is a qualified external call
						if sel, ok := xpr.(*ast.SelectorExpr); ok {
							et = o.getDepend(ctx, fs, afs, sel)
						}
						break
					}
				}
			}

			// Check if this is a local variable or parameter (e.g., ctx.Err(), r.Read())
			// If the object is bound to a local variable/parameter, it is neither a package
			// nor a function of the package.
			if et == nil && rti.Obj != nil && rti.Obj.Kind == ast.Var {
				// EXCEPT when the selector is a method reference to a module type
				// (e.g., m.setFunc in the handler map). In this case the
				// method is an entry of the package and must be a dependency.
				if sel, k := xpr.(*ast.SelectorExpr); k {
					et = o.getMethodValueEntry(fs, sel)
				}

				if et == nil {
					return true // safely skip
				}
			}

			// If still unresolved and this is a pure local call (e.g., MyFunc())
			if et == nil {
				if idt, ok := xpr.(*ast.Ident); ok {
					et = o.getLocDepend(ctx, fs, pkg, idt)
				}
			}

			if et == nil || et.IsEmpty() {
				return true
			}

			fd(et)
			return true
		})
	} else {
		o.u.Warning("[updFunc][File %s][Function %s][Entry %s (id: %d)] Skip body-less declaration", fs, tf.Name.Name, ent.GetFullPath(), ent.GetID())
	}

	if len(dep) > 0 {
		ent.AddDepend(slices.Collect(maps.Keys(dep))...)
	}

	// Re-add the updated entry to the package collection and log the result.
	ent.SetStatusParsed()
	ent.SetStatusVendor()
	ent.UnSetStatusOutdated()

	o.a.EntAdd(ent)
	o.u.Info("[updFunc][File %s][Function %s] Entry updated '%s' (id: %d) / Package '%s' (id %d) / Module '%s' (id: %d)", fs, tf.Name.Name, ent.GetFullPath(), ent.GetID(), ent.GetPkg().GetFullPath(), ent.GetPkgId(), ent.GetPkg().GetMod().GetMod(), ent.GetPkg().GetModId())
}

// getRCVFunc extracts the receiver from a method declaration and registers it as a
// dependency of the function entry.
//
// It handles both simple receiver types (e.g., "mdl") and generic receiver types
// (e.g., "mdl[M]" or "mdl[K, V]"). For each receiver, it resolves the base type
// expression to extract the type name, then looks up the type entry in the package
// and adds it as a dependency if found. Vendor receiver types also have their
// outdated status cleared.
func (o *mdl) getRCVFunc(pkg audids.ID, fs string, tf *ast.FuncDecl, rc map[string]string, dep map[audids.ID]bool, ent audent.Entry) {
	if tf.Recv == nil || len(tf.Recv.List) == 0 {
		return
	}

	for _, f := range tf.Recv.List {
		var (
			rcvn string
			rcvt string
		)

		if len(f.Names) > 0 {
			rcvn = f.Names[0].Name
		}

		bxp := o.resolveBaseTypeExpr(f.Type)

		// Handles simple identifiers AND generic types (e.g., mdl[M] or mdl[K, V])
		switch t := bxp.(type) {
		case *ast.Ident:
			rcvt = t.Name
		case *ast.IndexExpr:
			if idt, k := t.X.(*ast.Ident); k {
				rcvt = idt.Name
			}
		case *ast.IndexListExpr:
			if idt, k := t.X.(*ast.Ident); k {
				rcvt = idt.Name
			}
		}

		if len(rcvn) > 0 && len(rcvt) > 0 {
			rc[rcvn] = rcvt
			o.u.Info("[updFunc][File %s][Function %s][Entry %s (id: %d)] Find receiver %s => %s", fs, tf.Name.Name, ent.GetFullPath(), ent.GetID(), rcvn, rcvt)

			// Systematically bind the receiver type as a dependency of the method
			if et, er := o.findEntry(pkg, rcvt); er == nil && et != nil && !et.IsEmpty() {
				id := et.GetID()
				fn := et.GetFullPath()
				if id > 0 && !dep[id] {
					dep[id] = true
					if et.IsVendor() {
						o.a.UnSetStatusOutdated(id)
					}
					o.u.Info("[updFunc][File %s][Function %s][Entry %s (id: %d)] Adding dependency %s (id: %d)", fs, tf.Name.Name, ent.GetFullPath(), ent.GetID(), fn, id)
				}
			}
		}
	}
}

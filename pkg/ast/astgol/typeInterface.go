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

	audent "github.com/nabbar/auditor/pkg/data/entry"
	audids "github.com/nabbar/auditor/pkg/data/id"
	audprm "github.com/nabbar/auditor/pkg/data/params"
	audtps "github.com/nabbar/auditor/pkg/data/types"
)

// setInterface creates or merges an interface entry for a *ast.TypeSpec whose
// underlying type is *ast.InterfaceType.
//
// It validates the TypeSpec, confirms the underlying type is an InterfaceType,
// retrieves the source code, and creates an entry with EntryInterface as the
// code type. The type string is left empty; interface methods are populated
// later by updInterface.
//
// Parameters:
//   - ctx: Context for cancellation and timeout management.
//   - pkg: The package identifier containing this interface.
//   - fs: The file path containing the interface declaration.
//   - afs: The AST File providing source-code context.
//   - node: The AST Node expected to be *ast.TypeSpec with *ast.InterfaceType.
func (o *mdl) setInterface(ctx context.Context, pkg audids.ID, fs string, afs *ast.File, node ast.Node) {
	var (
		err error
		cnt []byte
		ent audent.Entry

		ok bool
		ts *ast.TypeSpec
		it *ast.InterfaceType
	)

	// Type-assert the node to *ast.TypeSpec. Validate that the type spec is not nil,
	// has a non-nil name, and the name is not empty.
	if ts, ok = node.(*ast.TypeSpec); !ok || ts == nil || ts.Name == nil || len(ts.Name.Name) < 1 {
		err = errors.New("invalid AST type spec declaration for interface")
		o.u.ErrorStack("[setInterface] trigger error", err)
		return
	}

	// Type-assert that ts.Type is an *ast.InterfaceType. If the type is not an interface,
	// this function cannot handle it and returns an error.
	if it, ok = ts.Type.(*ast.InterfaceType); !ok || it == nil {
		err = fmt.Errorf("invalid interface type for %s", ts.Name.Name)
		o.u.ErrorStack("[setInterface] trigger error", err)
		return
	}

	// Validate that a non-zero package identifier is provided.
	if pkg == 0 {
		err = errors.New("invalid nil package")
		o.u.ErrorStack("[setInterface] trigger error", err)
		return
	}

	o.u.Info("[setInterface][File %s][Interface %s] Setting entry interface", fs, ts.Name.Name)

	// Retrieve the raw source code for the TypeSpec node from the file.
	// This includes the interface declaration text and any associated documentation comments.
	cnt, err = o.getSrc(ctx, fs, afs, ts)
	if err != nil {
		err = fmt.Errorf("cannot retrieve content of file %s: %v", fs, err)
		o.u.ErrorStack("[setInterface] trigger error on retrieve source code", err)
		return
	}

	if len(cnt) < 1 {
		o.u.Warning("[setInterface] source code is empty")
	}

	// Create a new entry or merge with an existing one for this interface.
	// The type string is empty; interface methods are populated by updInterface.
	if ent = o.a.EntNewOrMerge(pkg, ts.Name.Name, "", audtps.EntryInterface, Lang, cnt); ent == nil || ent.IsEmpty() {
		err = fmt.Errorf("invalid interface %s in file %s", ts.Name.Name, fs)
		o.u.ErrorStack("[setInterface] trigger error on creating/updating entry", err)
		return
	}

	// Mark the entry as successfully parsed.
	ent.SetStatusParsed()
	ent.UnSetStatusOutdated()
	ent.UnSetStatusVendor()

	// Add the entry to the package collection and log the result.
	o.a.EntAdd(ent)
	o.u.Info("[setInterface][File %s][Interface %s] Entry added '%s' (id: %d) / Package '%s' (id %d) / Module '%s' (id: %d)", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID(), ent.GetPkg().GetFullPath(), ent.GetPkgId(), ent.GetPkg().GetMod().GetMod(), ent.GetPkg().GetModId())
}

// updInterface updates an existing interface entry by populating method signatures,
// input/output parameters, and dependency information.
//
// It locates the existing entry created by setInterface, then iterates over all
// method entries in the interface's Method list. For named methods, it type-asserts
// the method type to *ast.FuncType, extracts the method name, creates a parameter
// object with EntryFunction code type, and processes input/output parameters to
// create parameter objects and track dependencies. For embedded interfaces (no
// method names), it resolves the embedded type via getTypeDepend and registers it
// as both an input parameter and a dependency.
//
// Dependencies are deduplicated by entry identifier. Vendor dependencies have
// their outdated status cleared.
//
// Parameters:
//   - ctx: Context for cancellation and timeout management.
//   - pkg: The package identifier containing this interface.
//   - fs: The file path containing the interface declaration.
//   - afs: The AST File providing source-code context.
//   - node: The AST Node expected to be *ast.TypeSpec with *ast.InterfaceType.
func (o *mdl) updInterface(ctx context.Context, pkg audids.ID, fs string, afs *ast.File, node ast.Node) {
	var (
		err error
		dep = make(map[audids.ID]bool)
		ent audent.Entry

		ok bool
		ts *ast.TypeSpec
		it *ast.InterfaceType
		lp map[int]audprm.Params
		fd func(et audent.Entry, mn, in string)
	)

	// Type-assert the node to *ast.TypeSpec. Validate that the type spec is not nil,
	// has a non-nil name, and the name is not empty.
	if ts, ok = node.(*ast.TypeSpec); !ok || ts == nil || ts.Name == nil || len(ts.Name.Name) < 1 {
		err = errors.New("invalid AST type spec declaration for interface")
		o.u.ErrorStack("[updInterface] trigger error", err)
		return
	}

	// Type-assert that ts.Type is an *ast.InterfaceType.
	if it, ok = ts.Type.(*ast.InterfaceType); !ok || it == nil {
		err = fmt.Errorf("invalid interface type for %s", ts.Name.Name)
		o.u.ErrorStack("[updInterface] trigger error", err)
		return
	}

	// Validate that a non-zero package identifier is provided.
	if pkg == 0 {
		err = errors.New("invalid nil package")
		o.u.ErrorStack("[updInterface] trigger error", err)
		return
	}

	// Find the existing entry by package ID and interface name.
	if ent, err = o.findEntry(pkg, ts.Name.Name); err != nil {
		o.u.ErrorStack("[updInterface] trigger error on find entry", err)
		return
	} else if ent == nil || ent.IsEmpty() {
		err = fmt.Errorf("cannot find interface entry %s for package %d", ts.Name.Name, pkg)
		o.u.ErrorStack("[updInterface] trigger error on find entry", err)
		return
	}

	o.u.Info("[updInterface][File %s][Interface %s][Entry %s (id %d)] Updating entry interface", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID())

	for _, d := range ent.GetDependIds() {
		if d > 0 {
			dep[d] = true
		}
	}

	fd = func(et audent.Entry, mn, in string) {
		if et == nil || et.IsEmpty() {
			return
		}

		id := et.GetID()
		fn := et.GetFullPath()
		vd := et.IsVendor()

		if id < 1 {
			o.u.ErrorStackData(fmt.Sprintf("[updInterface][File %s][Interface %s][Entry %s (id %d)][Method %s] trigger error on getting Method %s params", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID(), mn, in), et, errors.New("empty ID for entry"))
			return
		}

		if dep[id] {
			return
		}

		dep[id] = true

		if vd {
			o.a.UnSetStatusOutdated(id)
		}

		o.u.Info("[updInterface][File %s][Interface %s][Entry %s (id %d)] Adding dependency %s (id: %d)", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID(), fn, id)
	}

	// Check and update the entry's type. Ensure it is set to EntryInterface with
	// an empty type string.
	if c, s := ent.GetType(); c != audtps.EntryInterface || s != "" {
		ent.SetType(audtps.EntryInterface, "")
	}

	// Process all methods declared in the interface.
	if it.Methods != nil {
		for _, m := range it.Methods.List {
			// Named method: extract function type, process parameters, and add to interface entry.
			if len(m.Names) > 0 {
				// Type-assert the method type to *ast.FuncType; if not a function
				// type, skip this method entry.
				ft, k := m.Type.(*ast.FuncType)
				if !k {
					continue
				}

				// Use the first name as the method name.
				mn := m.Names[0].Name
				// Create a new parameter object for this method with EntryFunction code type.
				mp := audprm.New(mn, audtps.EntryFunction)

				// Accumulate every field's params into one map, then set once.
				lp = make(map[int]audprm.Params)
				if ft.Params != nil {
					for _, p := range ft.Params.List {
						pr, dp, er := o.getParams(ctx, pkg, fs, afs, mn, p)

						if er != nil {
							o.u.ErrorStack(fmt.Sprintf("[updInterface][File %s][Interface %s][Entry %s (id %d)][Method %s] trigger error on getting input param of method", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID(), mn), er)
							lp[len(lp)] = nil
							continue
						}

						for _, pk := range slices.Sorted(maps.Keys(pr)) {
							o.u.Info("[updInterface][File %s][Interface %s][Entry %s (id %d)][Method %s] Adding input params %d => %s", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID(), mn, pk, pr[pk].String())
							lp[len(lp)] = pr[pk]
						}

						// Add dependencies from parameter types.
						for _, et := range dp {
							fd(et, mn, "input")
						}
					}
				}

				if len(lp) > 0 {
					mp.SetInput(lp)
				}

				// Same pattern for the results:
				lp = make(map[int]audprm.Params)
				if ft.Results != nil {
					for _, p := range ft.Results.List {
						pr, dp, er := o.getParams(ctx, pkg, fs, afs, mn, p)

						if er != nil {
							o.u.ErrorStack(fmt.Sprintf("[updInterface][File %s][Interface %s][Entry %s (id %d)][Method %s] trigger error on getting result params of method", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID(), mn), er)
							lp[len(lp)] = nil
							continue
						}

						for _, pk := range slices.Sorted(maps.Keys(pr)) {
							o.u.Info("[updInterface][File %s][Interface %s][Entry %s (id %d)][Method %s] Adding output result %d => %s", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID(), mn, pk, pr[pk].String())
							lp[len(lp)] = pr[pk]
						}

						for _, et := range dp {
							fd(et, mn, "output")
						}
					}
				}

				if len(lp) > 0 {
					mp.SetOutput(lp)
				}

				// Add the method parameter as an input to the interface entry.
				o.u.Info("[updInterface][File %s][Interface %s][Entry %s (id %d)] Adding method %s => %s", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID(), mp.GetName(), mp.String())
				ent.AddInput(mp)

			} else {
				// Embedded interface: no method names, just an embedded type.
				// Resolve the embedded type and add it as a dependency.
				for _, et := range o.getTypeDepend(ctx, fs, afs, pkg, m.Type) {
					if et != nil && !et.IsEmpty() {
						cd, st := et.GetType()
						id := et.GetID()
						fn := et.GetFullPath()
						vd := et.IsVendor()

						if id < 1 {
							o.u.ErrorStackData(fmt.Sprintf("[updInterface][File %s][Interface %s][Entry %s (id %d)] trigger error on getting embedded interface", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID()), et, errors.New("empty ID for entry"))
							continue
						}

						// Add the embedded type as an input parameter.
						ent.AddInput(audprm.New(st, cd))

						if dep[id] {
							continue
						}

						dep[id] = true

						if vd {
							o.a.UnSetStatusOutdated(id)
						}

						o.u.Info("[updInterface][File %s][Interface %s][Entry %s (id %d)] Adding dependency %s (id: %d)", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID(), fn, id)
					}
				}
			}
		}
	}

	if len(dep) > 0 {
		ent.AddDepend(slices.Collect(maps.Keys(dep))...)
	}

	// Re-add the updated entry to the package collection and log the result.
	ent.SetStatusParsed()
	ent.SetStatusVendor()
	ent.UnSetStatusOutdated()

	o.a.EntAdd(ent)
	o.u.Info("[updInterface][File %s][Interface %s] Entry updated '%s' (id: %d) / Package '%s' (id %d) / Module '%s' (id: %d)", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID(), ent.GetPkg().GetFullPath(), ent.GetPkgId(), ent.GetPkg().GetMod().GetMod(), ent.GetPkg().GetModId())
}

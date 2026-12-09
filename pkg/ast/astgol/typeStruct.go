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

// setStruct creates or merges a struct entry for a *ast.TypeSpec whose underlying
// type is *ast.StructType.
//
// It validates the TypeSpec, confirms the underlying type is a StructType, retrieves
// the source code, and creates an entry with EntryStruct as the code type. The type
// string is left empty; struct fields are populated later by updStruct.
//
// Parameters:
//   - ctx: Context for cancellation and timeout management.
//   - pkg: The package identifier containing this struct.
//   - fs: The file path containing the struct declaration.
//   - afs: The AST File providing source-code context.
//   - node: The AST Node expected to be *ast.TypeSpec with *ast.StructType.
func (o *mdl) setStruct(ctx context.Context, pkg audids.ID, fs string, afs *ast.File, node ast.Node) {
	var (
		err error
		cnt []byte
		ent audent.Entry

		ok bool
		ts *ast.TypeSpec
		st *ast.StructType
	)

	// Type-assert the node to *ast.TypeSpec. Validate that the type spec is not nil,
	// has a non-nil name, and the name is not empty.
	if ts, ok = node.(*ast.TypeSpec); !ok || ts == nil || ts.Name == nil || len(ts.Name.Name) < 1 {
		err = errors.New("invalid AST type spec declaration for struct")
		o.u.ErrorStack("[setStruct] trigger error", err)
		return
	}

	// Type-assert that ts.Type is an *ast.StructType.
	if st, ok = ts.Type.(*ast.StructType); !ok || st == nil {
		err = fmt.Errorf("invalid struct type for %s", ts.Name.Name)
		o.u.ErrorStack("[setStruct] trigger error", err)
		return
	}

	// Validate that a non-zero package identifier is provided.
	if pkg == 0 {
		err = errors.New("invalid nil package")
		o.u.ErrorStack("[setStruct] trigger error", err)
		return
	}

	o.u.Info("[setStruct][File %s][Struct %s] Setting entry struct", fs, ts.Name.Name)

	// Retrieve the raw source code for the TypeSpec node from the file.
	if cnt, err = o.getSrc(ctx, fs, afs, ts); err != nil {
		err = fmt.Errorf("cannot retrieve content of file %s: %v", fs, err)
		o.u.ErrorStack("[setStruct] trigger error on retrieve source code", err)
		return
	}

	if len(cnt) < 1 {
		o.u.Warning("[setStruct] source code is empty")
	}

	// Create a new entry or merge with an existing one for this struct.
	// The type string is empty; struct fields are populated by updStruct.
	if ent = o.a.EntNewOrMerge(pkg, ts.Name.Name, "", audtps.EntryStruct, Lang, cnt); ent == nil || ent.IsEmpty() {
		err = fmt.Errorf("invalid struct %s in file %s", ts.Name.Name, fs)
		o.u.ErrorStack("[setStruct] trigger error on creating/updating entry", err)
		return
	}

	// Mark the entry as successfully parsed.
	ent.SetStatusParsed()
	ent.UnSetStatusOutdated()
	ent.UnSetStatusVendor()

	// Add the entry to the package collection and log the result.
	o.a.EntAdd(ent)
	o.u.Info("[setStruct][File %s][Struct %s] Entry added '%s' (id: %d) / Package '%s' (id %d) / Module '%s' (id: %d)", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID(), ent.GetPkg().GetFullPath(), ent.GetPkgId(), ent.GetPkg().GetMod().GetMod(), ent.GetPkg().GetModId())
}

// updStruct updates an existing struct entry by processing struct fields to extract
// field types and dependencies.
//
// It locates the existing entry created by setStruct, then iterates over all struct
// fields. For each field, it uses getParams to extract field types and dependencies,
// adds field parameters as inputs to the struct entry, and collects type dependencies
// from field types. Dependencies are deduplicated by entry identifier.
//
// Parameters:
//   - ctx: Context for cancellation and timeout management.
//   - pkg: The package identifier containing this struct.
//   - fs: The file path containing the struct declaration.
//   - afs: The AST File providing source-code context.
//   - node: The AST Node expected to be *ast.TypeSpec with *ast.StructType.
func (o *mdl) updStruct(ctx context.Context, pkg audids.ID, fs string, afs *ast.File, node ast.Node) {
	var (
		err error
		dep = make(map[audids.ID]bool)
		ent audent.Entry

		ok bool
		ts *ast.TypeSpec
		st *ast.StructType
		lp = make(map[int]audprm.Params)
		fd func(et audent.Entry)
	)

	// Type-assert the node to *ast.TypeSpec. Validate that the type spec is not nil,
	// has a non-nil name, and the name is not empty.
	if ts, ok = node.(*ast.TypeSpec); !ok || ts == nil || ts.Name == nil || len(ts.Name.Name) < 1 {
		err = errors.New("invalid AST type spec declaration for struct")
		o.u.ErrorStack("[updStruct] trigger error", err)
		return
	}

	// Type-assert that ts.Type is an *ast.StructType.
	if st, ok = ts.Type.(*ast.StructType); !ok || st == nil {
		err = fmt.Errorf("invalid struct type for %s", ts.Name.Name)
		o.u.ErrorStack("[updStruct] trigger error", err)
		return
	}

	// Validate that a non-zero package identifier is provided.
	if pkg == 0 {
		err = errors.New("invalid nil package")
		o.u.ErrorStack("[updStruct] trigger error", err)
		return
	}

	// Find the existing entry by package ID and struct name.
	if ent, err = o.findEntry(pkg, ts.Name.Name); err != nil {
		o.u.ErrorStack("[updStruct] trigger error on find entry", err)
		return
	} else if ent == nil || ent.IsEmpty() {
		err = fmt.Errorf("cannot find struct entry %s for package %d", ts.Name.Name, pkg)
		o.u.ErrorStack("[updStruct] trigger error on find entry", err)
		return
	}

	o.u.Info("[updStruct][File %s][Struct %s][Entry %s (id %d)] Updating entry struct", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID())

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

		// Skip entries with invalid IDs (less than 1).
		if id < 1 {
			o.u.ErrorStackData(fmt.Sprintf("[updStruct][File %s][Struct %s][Entry %s (id %d)] trigger error on getting field dependencies", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID()), et, errors.New("empty ID for entry"))
			return
		}

		// Skip duplicate dependencies (same full path already processed).
		if dep[id] {
			return
		}

		dep[id] = true

		// If the dependency is from a vendor package, update its status
		// to indicate it is being used (not outdated).
		if vd {
			o.a.UnSetStatusOutdated(id)
		}

		// Add the dependency to the struct entry.
		o.u.Info("[updStruct][File %s][Struct %s][Entry %s (id %d)] Adding dependency %s (id: %d)", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID(), fn, id)
	}

	// Check and update the entry's type. Ensure it is set to EntryStruct with
	// an empty type string.
	if c, s := ent.GetType(); c != audtps.EntryStruct || s != "" {
		ent.SetType(audtps.EntryStruct, "")
	}

	// Process all fields declared in the struct.
	if st.Fields != nil {
		for _, f := range st.Fields.List {
			// Use getParams to extract field types, parameter objects, and dependencies.
			pr, dp, er := o.getParams(ctx, pkg, fs, afs, ts.Name.Name, f)

			if er != nil {
				o.u.ErrorStack(fmt.Sprintf("[updStruct][File %s][Struct %s][Entry %s (id %d)] trigger error retrieve field", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID()), er)
				lp[len(lp)] = nil
				continue
			}

			// Add the extracted field parameters as inputs to the struct entry.
			for _, k := range slices.Sorted(maps.Keys(pr)) {
				o.u.Info("[updStruct][File %s][Struct %s][Entry %s (id %d)] Adding input param %d => %s", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID(), k, pr[k].String())
				lp[len(lp)] = pr[k]
			}

			// Collect type dependencies from field types (e.g., imported types used as field types).
			for _, et := range dp {
				fd(et)
			}
		}
	}

	if len(lp) > 0 {
		ent.SetInputs(lp)
	}

	if len(dep) > 0 {
		ent.AddDepend(slices.Collect(maps.Keys(dep))...)
	}

	// Re-add the updated entry to the package collection and log the result.
	ent.SetStatusParsed()
	ent.SetStatusVendor()
	ent.UnSetStatusOutdated()

	o.a.EntAdd(ent)
	o.u.Info("[updStruct][File %s][Struct %s] Entry updated '%s' (id: %d) / Package '%s' (id %d) / Module '%s' (id: %d)", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID(), ent.GetPkg().GetFullPath(), ent.GetPkgId(), ent.GetPkg().GetMod().GetMod(), ent.GetPkg().GetModId())
}

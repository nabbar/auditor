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
	audtps "github.com/nabbar/auditor/pkg/data/types"
)

// setPrimitive creates or merges a primitive-type entry for a *ast.TypeSpec node.
//
// Primitive types are type definitions based on built-in Go types (e.g., "type MyInt int",
// "type MyString string"). It validates the TypeSpec, retrieves the source code, classifies
// the type via parseExprCode, and verifies the classification is EntryPrimitive before
// creating the entry.
//
// Parameters:
//   - ctx: Context for cancellation and timeout management.
//   - pkg: The package identifier containing this primitive type.
//   - fs: The file path containing the type declaration.
//   - afs: The AST File providing source-code context.
//   - node: The AST Node expected to be *ast.TypeSpec.
func (o *mdl) setPrimitive(ctx context.Context, pkg audids.ID, fs string, afs *ast.File, node ast.Node) {
	var (
		err error
		cnt []byte
		ent audent.Entry
		tpc audtps.CodeType
		tps string

		ok bool
		ts *ast.TypeSpec
	)

	// Type-assert the node to *ast.TypeSpec. Validate that the type spec is not nil,
	// has a non-nil name, and the name is not empty.
	ts, ok = node.(*ast.TypeSpec)
	if !ok || ts == nil || ts.Name == nil || len(ts.Name.Name) < 1 {
		err = errors.New("invalid AST type spec for primitive")
		o.u.ErrorStack("[setPrimitive] trigger error", err)
		return
	}

	// Validate that a non-zero package identifier is provided.
	if pkg == 0 {
		err = errors.New("invalid nil package")
		o.u.ErrorStack("[setPrimitive] trigger error", err)
		return
	}

	o.u.Info("[setPrimitive][File %s][Primitive %s] Setting entry primitive", fs, ts.Name.Name)

	// Retrieve the raw source code for the TypeSpec node from the file.
	cnt, err = o.getSrc(ctx, fs, afs, ts)
	if err != nil {
		o.u.ErrorStack("[setPrimitive] trigger error on retrieve source code", err)
		return
	}

	if len(cnt) < 1 {
		o.u.Warning("[setPrimitive] source code is empty")
	}

	// Use parseExprCode to determine the type classification and string representation
	// of the type expression (ts.Type).
	tpc, tps, ok = o.parseExprCode(ctx, fs, ts.Type)

	if !ok {
		err = fmt.Errorf("cannot identify type entry for %s", ts.Name.Name)
		o.u.ErrorStack("[setPrimitive] trigger error on retrieve type/code", err)
		return
	}

	// Verify that the parsed type is EntryPrimitive.
	if tpc != audtps.EntryPrimitive {
		err = fmt.Errorf("invalid entry primitive for %s: %s - %s", ts.Name.Name, tpc, tps)
		o.u.ErrorStack("[setPrimitive] trigger error on checking type/code", err)
		return
	}

	// Create a new entry or merge with an existing one for this primitive type.
	if ent = o.a.EntNewOrMerge(pkg, ts.Name.Name, tps, audtps.EntryPrimitive, Lang, cnt); ent == nil || ent.IsEmpty() {
		err = fmt.Errorf("invalid primitive entry %s", ts.Name.Name)
		o.u.ErrorStack("[setPrimitive] trigger error on creating/updating entry", err)
		return
	}

	// Mark the entry as successfully parsed.
	ent.SetStatusParsed()
	ent.UnSetStatusOutdated()
	ent.UnSetStatusVendor()

	// Add the entry to the package collection and log the result.
	o.a.EntAdd(ent)
	o.u.Info("[setPrimitive][File %s][Primitive %s] Entry added '%s' (id: %d) / Package '%s' (id %d) / Module '%s' (id: %d)", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID(), ent.GetPkg().GetFullPath(), ent.GetPkgId(), ent.GetPkg().GetMod().GetMod(), ent.GetPkg().GetModId())
}

// updPrimitive updates an existing primitive-type entry by validating the type
// classification and collecting type dependencies.
//
// It locates the existing entry, classifies the type via parseExprCode, and verifies
// it is still EntryPrimitive. If the type string has changed, the entry is updated.
// Type dependencies from the type expression are collected and deduplicated.
//
// Parameters:
//   - ctx: Context for cancellation and timeout management.
//   - pkg: The package identifier containing this primitive type.
//   - fs: The file path containing the type declaration.
//   - afs: The AST File providing source-code context.
//   - node: The AST Node expected to be *ast.TypeSpec.
func (o *mdl) updPrimitive(ctx context.Context, pkg audids.ID, fs string, afs *ast.File, node ast.Node) {
	var (
		err error
		dep = make(map[audids.ID]bool)
		ent audent.Entry
		tpc audtps.CodeType
		tps string

		ok bool
		ts *ast.TypeSpec
	)

	// Type-assert the node to *ast.TypeSpec. Validate that the type spec is not nil,
	// has a non-nil name, and the name is not empty.
	ts, ok = node.(*ast.TypeSpec)
	if !ok || ts == nil || ts.Name == nil || len(ts.Name.Name) < 1 {
		err = errors.New("invalid AST type spec for primitive")
		o.u.ErrorStack(fmt.Sprintf("[updPrimitive][File %s] trigger error", fs), err)
		return
	}

	// Validate that a non-zero package identifier is provided.
	if pkg == 0 {
		err = errors.New("invalid nil package")
		o.u.ErrorStack(fmt.Sprintf("[updPrimitive][File %s][Primitive %s] trigger error", fs, ts.Name.Name), err)
		return
	}

	// Find the existing entry by package ID and type name.
	if ent, err = o.findEntry(pkg, ts.Name.Name); err != nil {
		o.u.ErrorStack(fmt.Sprintf("[updPrimitive][File %s][Primitive %s] trigger error on finding entry", fs, ts.Name.Name), err)
		return
	} else if ent == nil || ent.IsEmpty() {
		err = fmt.Errorf("cannot find primitive entry %s for package %d", ts.Name.Name, pkg)
		o.u.ErrorStack(fmt.Sprintf("[updPrimitive][File %s][Primitive %s] trigger error on finding entry", fs, ts.Name.Name), err)
		return
	}

	o.u.Info("[updPrimitive][File %s][Primitive %s][Entry %s (id %d)] Updating entry primitive", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID())

	// Use parseExprCode to determine the type classification and string representation
	// of the type expression (ts.Type).
	tpc, tps, ok = o.parseExprCode(ctx, fs, ts.Type)

	if !ok {
		err = fmt.Errorf("cannot identify type entry for %s", ts.Name.Name)
		o.u.ErrorStack(fmt.Sprintf("[updPrimitive][File %s][Primitive %s][Entry %s (id %d)] trigger error on retrieve type/code", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID()), err)
		return
	}

	// Verify that the parsed type is EntryPrimitive.
	if tpc != audtps.EntryPrimitive {
		err = fmt.Errorf("invalid entry primitive for %s: %s - %s", ts.Name.Name, tpc, tps)
		o.u.ErrorStack(fmt.Sprintf("[updPrimitive][File %s][Primitive %s][Entry %s (id %d)] trigger error on checking type/code", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID()), err)
		return
	}

	// Check and update the entry's type. If the code type or type string
	// has changed, update the entry with the new type information.
	if c, s := ent.GetType(); c != audtps.EntryPrimitive || s != tps {
		ent.SetType(audtps.EntryPrimitive, tps)
	}

	// Collect type dependencies from the type expression (ts.Type).
	// Dependencies are tracked using a deduplication map to avoid duplicates.
	for _, et := range o.getTypeDepend(ctx, fs, afs, pkg, ts.Type) {
		if et != nil && !et.IsEmpty() {
			id := et.GetID()
			fn := et.GetFullPath()
			vd := et.IsVendor()

			// Skip entries with invalid IDs (less than 1).
			if id < 1 {
				o.u.ErrorStackData(fmt.Sprintf("[updPrimitive][File %s][Primitive %s][Entry %s (id %d)] trigger error on getting dependencies", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID()), et, errors.New("empty ID for entry"))
				continue
			}

			// Skip duplicate dependencies (same full path already processed).
			if dep[id] {
				continue
			}

			dep[id] = true

			// If the dependency is from a vendor package, update its status
			// to indicate it is being used (not outdated).
			if vd {
				o.a.UnSetStatusOutdated(id)
			}

			// Add the dependency to the primitive type entry.
			o.u.Info("[updPrimitive][File %s][Primitive %s][Entry %s (id %d)] Adding dependency %s (id: %d)", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID(), fn, id)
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
	o.u.Info("[updPrimitive][File %s][Primitive %s] Entry updated '%s' (id: %d) / Package '%s' (id %d) / Module '%s' (id: %d)", fs, ts.Name.Name, ent.GetFullPath(), ent.GetID(), ent.GetPkg().GetFullPath(), ent.GetPkgId(), ent.GetPkg().GetMod().GetMod(), ent.GetPkg().GetModId())
}

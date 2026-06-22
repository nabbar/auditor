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

// setConstant creates or merges a constant entry for a *ast.ValueSpec node.
//
// It iterates over each named constant in the ValueSpec, skipping blank identifiers
// and unnamed constants. For each valid name, it retrieves the source code via getSrc,
// determines the type (explicit, inherited from the GenDecl block, or inferred from
// the assigned value expression), and creates or merges an entry with EntryConstant
// as the code type. The entry status is set to Parsed, vendor/outdated flags are
// configured, and the entry is registered in the package collection.
//
// Parameters:
//   - ctx: Context for cancellation and timeout management.
//   - pkg: The package identifier containing this constant.
//   - fs: The file path containing the constant declaration.
//   - afs: The AST File providing source-code context.
//   - node: The AST Node expected to be *ast.ValueSpec.
func (o *mdl) setConstant(ctx context.Context, pkg audids.ID, fs string, afs *ast.File, node ast.Node) {
	var (
		err error
		cnt []byte
		ent audent.Entry
		tps string

		ok bool
		vs *ast.ValueSpec
	)

	// Type-assert the node to *ast.ValueSpec. If the node is not a ValueSpec,
	// or if it is nil, or if it contains no names, the declaration is invalid
	// and processing is aborted with an error.
	vs, ok = node.(*ast.ValueSpec)

	if !ok || vs == nil || len(vs.Names) < 1 {
		err = errors.New("invalid AST type spec for constant")
		o.u.ErrorStack("[setConstant] trigger error", err)
		return
	}

	// Validate that a non-zero package identifier is provided. A zero package ID
	// indicates that the package has not been properly registered, which would
	// make it impossible to associate the constant entry with a package.
	if pkg == 0 {
		err = errors.New("invalid nil package")
		o.u.ErrorStack("[setConstant] trigger error", err)
		return
	}

	// Retrieve the raw source code for the ValueSpec node from the file.
	// This includes the constant declaration text and any associated documentation
	// comments, which will be stored with the entry for reference.
	cnt, err = o.getSrc(ctx, fs, afs, vs)
	if err != nil {
		o.u.ErrorStack("[setConstant] trigger error on retrieve source code", err)
		return
	}

	if len(cnt) < 1 {
		o.u.Warning("[setConstant] source code is empty")
	}

	// Iterate over all names declared in this ValueSpec. A single ValueSpec can
	// declare multiple constants (e.g., "const (a, b, c = 1, 2, 3)").
	for i, itm := range vs.Names {
		// Skip nil entries, empty names, and blank identifiers (_).
		// Blank identifiers are not valid constant names and should be ignored.
		if itm == nil || len(itm.Name) < 1 || itm.Name == "_" {
			continue
		}

		o.u.Info("[setConstant][File %s][Constant %s] Setting entry constant", fs, itm.Name)

		// Attempt to retrieve the explicit or inherited type.
		// For const blocks using iota and a shared type, the type may be declared
		// on an earlier ValueSpec in the same block and inherited by subsequent ones.
		_, tps, ok = o.parseValueSpecType(ctx, fs, afs, vs)
		if !ok {
			var vals = vs.Values

			// If there are no explicit values on this ValueSpec, try to inherit
			// values from a previous ValueSpec in the same GenDecl block.
			if len(vals) < 1 {
				_, vals = o.getInheritedValueSpec(afs, vs)
			}

			// Implicit type inferred from the corresponding value expression.
			// If this ValueSpec has multiple values, use the value at index i.
			// If there is only one value, use it for all names (shared type).
			if len(vals) > i && vals[i] != nil {
				_, tps, ok = o.parseExprTypeFromExpr(ctx, fs, vals[i])
			} else if len(vals) == 1 && vals[0] != nil {
				_, tps, ok = o.parseExprTypeFromExpr(ctx, fs, vals[0])
			}
		}

		// If the type could not be determined through any method, log an error
		// and skip this constant. Processing continues with the next constant.
		if !ok {
			err = fmt.Errorf("cannot identify type entry for %s", itm.Name)
			o.u.ErrorStack("[setConstant] trigger error on identify type/code", err)
			continue
		}

		// Create a new entry or merge with an existing one for this constant.
		// EntNewOrMerge handles both creation of new entries and updating of
		// existing entries with the same name in the same package.
		if ent = o.a.EntNewOrMerge(pkg, itm.Name, tps, audtps.EntryConstant, Lang, cnt); ent == nil || ent.IsEmpty() {
			err = fmt.Errorf("invalid constant entry %s", itm.Name)
			o.u.ErrorStack("[setConstant] trigger error on creating/updating entry", err)
			continue
		}

		// Mark the entry as successfully parsed.
		ent.SetStatusParsed()
		ent.UnSetStatusOutdated()
		ent.UnSetStatusVendor()

		// Add the entry to the package collection and log the result with full
		// identification including entry ID, package path, and module information.
		o.a.EntAdd(ent)
		o.u.Info("[setConstant][File %s][Constant %s] Entry added '%s' (id: %d) / Package '%s' (id %d) / Module '%s' (id: %d)", fs, itm.Name, ent.GetFullPath(), ent.GetID(), ent.GetPkg().GetFullPath(), ent.GetPkgId(), ent.GetPkg().GetMod().GetMod(), ent.GetPkg().GetModId())
	}
}

// updConstant updates an existing constant entry by validating its type and
// collecting type dependencies.
//
// Unlike setConstant, it does not retrieve source code since the entry already
// exists. It determines the type (explicit, inherited, or inferred), locates the
// existing entry, updates the type if changed, and collects type dependencies
// from the parent expression. Dependencies are deduplicated by entry identifier,
// and vendor dependencies have their outdated status cleared.
//
// Parameters:
//   - ctx: Context for cancellation and timeout management.
//   - pkg: The package identifier containing this constant.
//   - fs: The file path containing the constant declaration.
//   - afs: The AST File providing source-code context.
//   - node: The AST Node expected to be *ast.ValueSpec.
func (o *mdl) updConstant(ctx context.Context, pkg audids.ID, fs string, afs *ast.File, node ast.Node) {
	var (
		err error
		dep map[audids.ID]bool
		ent audent.Entry
		tps string

		ok bool
		vs *ast.ValueSpec
		pr ast.Expr
	)

	// Type-assert the node to *ast.ValueSpec. If the node is not a ValueSpec,
	// or if it is nil, or if it contains no names, the declaration is invalid
	// and processing is aborted with an error.
	vs, ok = node.(*ast.ValueSpec)

	if !ok || vs == nil || len(vs.Names) < 1 {
		err = errors.New("invalid AST type spec for constant")
		o.u.ErrorStack("[updConstant] trigger error", err)
		return
	}

	// Validate that a non-zero package identifier is provided.
	if pkg == 0 {
		err = errors.New("invalid nil package")
		o.u.ErrorStack("[updConstant] trigger error", err)
		return
	}

	// Iterate over all names declared in this ValueSpec.
	for i, itm := range vs.Names {
		// Skip nil entries, empty names, and blank identifiers (_).
		if itm == nil || len(itm.Name) < 1 || itm.Name == "_" {
			continue
		}

		pr = nil
		dep = make(map[audids.ID]bool)

		// Attempt to retrieve the explicit or inherited type.
		// For const blocks using iota and a shared type, the type may be declared
		// on an earlier ValueSpec in the same block and inherited by subsequent ones.
		_, tps, ok = o.parseValueSpecType(ctx, fs, afs, vs)
		if !ok {
			var vals = vs.Values

			// If there are no explicit values on this ValueSpec, try to inherit
			// values from a previous ValueSpec in the same GenDecl block.
			if len(vals) < 1 {
				_, vals = o.getInheritedValueSpec(afs, vs)
			}

			// Implicit type inferred from the corresponding value expression.
			// The parent expression (pr) is captured for dependency tracking.
			if len(vals) > i && vals[i] != nil {
				pr = vals[i]
				_, tps, ok = o.parseExprTypeFromExpr(ctx, fs, vals[i])
			} else if len(vals) == 1 && vals[0] != nil {
				pr = vals[0]
				_, tps, ok = o.parseExprTypeFromExpr(ctx, fs, vals[0])
			}
		} else {
			// If the type is explicitly declared (vs.Type != nil), use it as the
			// parent expression for dependency tracking.
			// Otherwise, inherit values from a previous ValueSpec in the block.
			if vs.Type != nil {
				pr = vs.Type
			} else {
				// The type was inherited from a preceding ValueSpec in the same
				// block: prefer the inherited TYPE expression (it carries the
				// actual type dependency) and only fall back to the inherited
				// values when no type was declared anywhere in the block.
				tpe, vals := o.getInheritedValueSpec(afs, vs)
				if tpe != nil {
					pr = tpe
				} else if len(vals) > i && vals[i] != nil {
					pr = vals[i]
				} else if len(vals) == 1 && vals[0] != nil {
					pr = vals[0]
				}
			}
		}

		// If the type could not be determined, log an error and skip this constant.
		if !ok {
			err = fmt.Errorf("cannot identify type entry for %s", itm.Name)
			o.u.ErrorStack(fmt.Sprintf("[updConstant][File %s][Constant %s] trigger error on checking type/code", fs, itm.Name), err)
			continue
		}

		// Find the existing entry by package ID and constant name.
		// If the entry does not exist, log an error and skip.
		if ent, err = o.findEntry(pkg, itm.Name); err != nil {
			o.u.ErrorStack("[updConstant] trigger error on find constant entry", err)
			continue
		} else if ent == nil || ent.IsEmpty() {
			err = fmt.Errorf("cannot find constant entry %s for package %d", itm.Name, pkg)
			o.u.ErrorStack(fmt.Sprintf("[updConstant][File %s][Constant %s] trigger error on find constant entry", fs, itm.Name), err)
			continue
		}

		o.u.Info("[updConstant][File %s][Constant %s][Entry %s (id %d)] Updating entry constant", fs, itm.Name, ent.GetFullPath(), ent.GetID())

		// Check and update the entry's type. If the code type or type string
		// has changed, update the entry with the new type information.
		if c, s := ent.GetType(); c != audtps.EntryConstant || s != tps {
			ent.SetType(audtps.EntryConstant, tps)
		}

		// Collect type dependencies from the parent expression (pr).
		// Dependencies are tracked using a deduplication map to avoid adding
		// the same dependency multiple times.
		for _, et := range o.getTypeDepend(ctx, fs, afs, pkg, pr) {
			if et != nil && !et.IsEmpty() {
				id := et.GetID()
				fn := et.GetFullPath()
				vd := et.IsVendor()

				// Skip entries with invalid IDs (less than 1).
				if id < 1 {
					o.u.ErrorStackData(fmt.Sprintf("[updConstant][File %s][Constant %s][Entry %s (id %d)] trigger error on getting dependencies", fs, itm.Name, ent.GetFullPath(), ent.GetID()), et, errors.New("empty ID for entry"))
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

				// Add the dependency to the constant entry.
				o.u.Info("[updConstant][File %s][Constant %s][Entry %s (id %d)] Adding dependency %s (id: %d)", fs, itm.Name, ent.GetFullPath(), ent.GetID(), fn, id)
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
		o.u.Info("[updConstant][File %s][Constant %s] Entry updated '%s' (id: %d) / Package '%s' (id %d) / Module '%s' (id: %d)", fs, itm.Name, ent.GetFullPath(), ent.GetID(), ent.GetPkg().GetFullPath(), ent.GetPkgId(), ent.GetPkg().GetMod().GetMod(), ent.GetPkg().GetModId())
	}
}

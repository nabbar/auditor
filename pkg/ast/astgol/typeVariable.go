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

// setVariable creates or merges a variable entry for a *ast.ValueSpec node.
//
// It iterates over each named variable in the ValueSpec, skipping blank identifiers
// and unnamed variables. For each valid name, it retrieves the source code via getSrc,
// determines the type (explicit, inherited from the GenDecl block, or inferred from
// the assigned value expression), and creates or merges an entry with EntryVariable
// as the code type. The entry status is set to Parsed, vendor/outdated flags are
// configured, and the entry is registered in the package collection.
//
// Parameters:
//   - ctx: Context for cancellation and timeout management.
//   - pkg: The package identifier containing this variable.
//   - fs: The file path containing the variable declaration.
//   - afs: The AST File providing source-code context.
//   - node: The AST Node expected to be *ast.ValueSpec.
func (o *mdl) setVariable(ctx context.Context, pkg audids.ID, fs string, afs *ast.File, node ast.Node) {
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
		err = errors.New("invalid AST type spec for variable")
		o.u.ErrorStack("[setVariable] trigger error", err)
		return
	}

	// Validate that a non-zero package identifier is provided.
	if pkg == 0 {
		err = errors.New("invalid nil package")
		o.u.ErrorStack("[setVariable] trigger error", err)
		return
	}

	// Retrieve the raw source code for the ValueSpec node from the file.
	cnt, err = o.getSrc(ctx, fs, afs, vs)
	if err != nil {
		o.u.ErrorStack("[setVariable] trigger error on retrieve source code", err)
		return
	}

	if len(cnt) < 1 {
		o.u.Warning("[setVariable] source code is empty")
	}

	// Iterate over all names declared in this ValueSpec.
	for i, itm := range vs.Names {
		// Skip nil entries, empty names, and blank identifiers (_).
		if itm == nil || len(itm.Name) < 1 || itm.Name == "_" {
			continue
		}

		o.u.Info("[setVariable][File %s][Variable %s] Setting entry variable", fs, itm.Name)

		// Attempt to retrieve the explicit or inherited type.
		_, tps, ok = o.parseValueSpecType(ctx, fs, afs, vs)
		if !ok {
			var vals = vs.Values

			// If there are no explicit values on this ValueSpec, try to inherit
			// values from a previous ValueSpec in the same GenDecl block.
			if len(vals) < 1 {
				_, vals = o.getInheritedValueSpec(afs, vs)
			}

			// Implicit type inferred from the corresponding value expression.
			if len(vals) > i && vals[i] != nil {
				_, tps, ok = o.parseExprTypeFromExpr(ctx, fs, vals[i])
			} else if len(vals) == 1 && vals[0] != nil {
				_, tps, ok = o.parseExprTypeFromExpr(ctx, fs, vals[0])
			}

			// last-resort exact resolution through the type checker
			// (TypesInfo.TypeOf) on the value expression, e.g. for a
			// conversion written as *(*T)(x).
			if !ok {
				if len(vals) > i && vals[i] != nil {
					_, tps, ok = o.parseTypeOfInfo(fs, vals[i])
				} else if len(vals) == 1 && vals[0] != nil {
					_, tps, ok = o.parseTypeOfInfo(fs, vals[0])
				}
			}
		}

		// If the type could not be determined, skip this variable (best-effort):
		// no entry is created, and valid code must not raise an ErrorStack.
		if !ok {
			o.u.Info("[setVariable][File %s][Variable %s] Skip entry variable: cannot identify type", fs, itm.Name)
			continue
		}

		// Create a new entry or merge with an existing one for this variable.
		if ent = o.a.EntNewOrMerge(pkg, itm.Name, tps, audtps.EntryVariable, Lang, cnt); ent == nil || ent.IsEmpty() {
			err = fmt.Errorf("invalid variable entry %s", itm.Name)
			o.u.ErrorStack("[setVariable] trigger error on creating/updating entry", err)
			continue
		}

		// Mark the entry as successfully parsed.
		ent.SetStatusParsed()
		ent.UnSetStatusOutdated()
		ent.UnSetStatusVendor()

		// Add the entry to the package collection and log the result.
		o.a.EntAdd(ent)
		o.u.Info("[setVariable][File %s][Variable %s] Entry added '%s' (id: %d) / Package '%s' (id %d) / Module '%s' (id: %d)", fs, itm.Name, ent.GetFullPath(), ent.GetID(), ent.GetPkg().GetFullPath(), ent.GetPkgId(), ent.GetPkg().GetMod().GetMod(), ent.GetPkg().GetModId())
	}
}

// updVariable updates an existing variable entry by validating its type and
// collecting type dependencies.
//
// Unlike setVariable, it does not retrieve source code since the entry already
// exists. It determines the type (explicit, inherited, or inferred), locates the
// existing entry, updates the type if changed, and collects type dependencies
// from the parent expression. Dependencies are deduplicated by entry identifier,
// and vendor dependencies have their outdated status cleared.
//
// Parameters:
//   - ctx: Context for cancellation and timeout management.
//   - pkg: The package identifier containing this variable.
//   - fs: The file path containing the variable declaration.
//   - afs: The AST File providing source-code context.
//   - node: The AST Node expected to be *ast.ValueSpec.
func (o *mdl) updVariable(ctx context.Context, pkg audids.ID, fs string, afs *ast.File, node ast.Node) {
	var (
		err error
		dep map[audids.ID]bool
		ent audent.Entry
		tps string

		ok bool
		vs *ast.ValueSpec
		pr ast.Expr
	)

	// Type-assert the node to *ast.ValueSpec.
	vs, ok = node.(*ast.ValueSpec)

	if !ok || vs == nil || len(vs.Names) < 1 {
		err = errors.New("invalid AST type spec for variable")
		o.u.ErrorStack("[updVariable] trigger error", err)
		return
	}

	// Validate that a non-zero package identifier is provided.
	if pkg == 0 {
		err = errors.New("invalid nil package")
		o.u.ErrorStack("[updVariable] trigger error", err)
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
		_, tps, ok = o.parseValueSpecType(ctx, fs, afs, vs)
		if !ok {
			var vals = vs.Values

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

			// last-resort exact resolution through the type checker
			// (TypesInfo.TypeOf) on the value expression, e.g. for a
			// conversion written as *(*T)(x).
			if !ok {
				if len(vals) > i && vals[i] != nil {
					_, tps, ok = o.parseTypeOfInfo(fs, vals[i])
				} else if len(vals) == 1 && vals[0] != nil {
					_, tps, ok = o.parseTypeOfInfo(fs, vals[0])
				}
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

		// If the type could not be determined, skip this variable (best-effort):
		// the existing entry is left untouched, and valid code must not raise
		// an ErrorStack.
		if !ok {
			o.u.Info("[updVariable][File %s][Variable %s] Skip entry variable: cannot identify type", fs, itm.Name)
			continue
		}

		// Find the existing entry by package ID and variable name.
		if ent, err = o.findEntry(pkg, itm.Name); err != nil {
			o.u.ErrorStack("[updVariable] trigger error on find variable entry", err)
			continue
		} else if ent == nil || ent.IsEmpty() {
			err = fmt.Errorf("cannot find variable entry %s for package %d", itm.Name, pkg)
			o.u.ErrorStack(fmt.Sprintf("[updVariable][File %s][Variable %s] trigger error on find variable entry", fs, itm.Name), err)
			continue
		}

		o.u.Info("[updVariable][File %s][Variable %s][Entry %s (id %d)] Updating entry variable", fs, itm.Name, ent.GetFullPath(), ent.GetID())

		// Check and update the entry's type.
		if c, s := ent.GetType(); c != audtps.EntryVariable || s != tps {
			ent.SetType(audtps.EntryVariable, tps)
		}

		// Collect type dependencies from the parent expression (pr).
		for _, et := range o.getTypeDepend(ctx, fs, afs, pkg, pr) {
			if et != nil && !et.IsEmpty() {
				id := et.GetID()
				fn := et.GetFullPath()
				vd := et.IsVendor()

				if id < 1 {
					o.u.ErrorStackData(fmt.Sprintf("[updVariable][File %s][Variable %s][Entry %s (id %d)] trigger error on getting dependencies", fs, itm.Name, ent.GetFullPath(), ent.GetID()), et, errors.New("empty ID for entry"))
					continue
				}

				if dep[id] {
					continue
				}

				dep[id] = true

				if vd {
					o.a.UnSetStatusOutdated(id)
				}

				o.u.Info("[updVariable][File %s][Variable %s][Entry %s (id %d)] Adding dependency %s (id: %d)", fs, itm.Name, ent.GetFullPath(), ent.GetID(), fn, id)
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
		o.u.Info("[updVariable][File %s][Variable %s] Entry updated '%s' (id: %d) / Package '%s' (id %d) / Module '%s' (id: %d)", fs, itm.Name, ent.GetFullPath(), ent.GetID(), ent.GetPkg().GetFullPath(), ent.GetPkgId(), ent.GetPkg().GetMod().GetMod(), ent.GetPkg().GetModId())
	}
}

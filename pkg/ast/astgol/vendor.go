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
	"bytes"
	"context"
	"fmt"
	"go/ast"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	audids "github.com/nabbar/auditor/pkg/data/id"
	audmod "github.com/nabbar/auditor/pkg/data/mod"
	audpkg "github.com/nabbar/auditor/pkg/data/pkg"
	astgop "golang.org/x/tools/go/packages"
)

// sep is the platform-specific file path separator character. It is used to
// distinguish directory levels in file system paths when resolving vendor
// directory prefixes, detecting internal packages, and constructing package
// paths during module and package discovery operations.
var sep = string(filepath.Separator)

// initVendor prepares the vendor directory for the current Go module by
// sequentially executing three Go module commands: go mod tidy, go mod download
// all, and go mod vendor. These commands ensure that the module's dependencies
// are resolved, downloaded to the local module cache, and copied into a
// vendor/ directory under the module root, enabling offline and reproducible
// builds. The function uses exec.CommandContext to run each command in the
// module's working directory as returned by o.getDirWork(). Combined output
// from each command is captured and logged on failure. If any command exits
// with a non-zero status or the supplied context is canceled, the function
// returns immediately with the encountered error.
//
// Parameters:
//   - ctx context.Context: the context for cancellation checks. It is passed
//     to exec.CommandContext so that a cancellation signal aborts the current
//     command and returns immediately.
//
// Returns:
//   - error: nil on success; an error if any of the three go module commands
//     (go mod tidy, go mod download all, go mod vendor) exits with a non-zero
//     status, or if the context is canceled during execution.
func (o *mdl) initVendor(ctx context.Context) error {
	var od = o.getDirWork()

	o.u.Info("[Path: %s] Preparing vendor folder", od)

	lst := [][]string{
		{"mod", "tidy"},
		{"mod", "download", "all"},
		{"mod", "vendor"},
	}

	for _, args := range lst {
		cmd := exec.CommandContext(ctx, "go", args...) // #nosec

		cmd.Dir = od // set working directory to the go.mod root for module commands

		// capture combined output to include in error message on failure
		if out, err := cmd.CombinedOutput(); err != nil {
			o.u.ErrorStack(fmt.Sprintf("go %s failed: %s", strings.Join(args, " "), string(out)), err)
			return err
		}

		if ctx.Err() != nil {
			return ctx.Err()
		}
	}

	o.u.Info("[Path: %s] Successfully vendoring folder", od)
	return nil
}

// parseGoMod parses the contents of a go.mod file represented as a byte slice
// and extracts the module name declared by the module directive and the list of
// module dependencies declared in require blocks. The function processes the
// input line by line, skipping blank lines and comments. When it encounters a
// module directive, it extracts the module name from the second field. For
// require blocks spanning multiple lines, it collects the first field of each
// line as a dependency until the closing parenthesis is reached. Single-line
// require directives contribute their second field as a dependency. The parsed
// module name and the ordered list of dependency names are returned together.
//
// Parameters:
//   - c []byte: the raw bytes of the go.mod file contents. It is split by
//     newline and processed line by line to extract the module name and
//     dependency list.
//
// Returns:
//   - string: the module name extracted from the module directive in go.mod.
//     Empty string if no module directive is found.
//   - []string: the ordered list of module dependencies extracted from require
//     blocks (both multi-line and single-line forms). Empty slice if no
//     dependencies are found.
func (o *mdl) parseGoMod(c []byte) (string, []string) {
	var (
		mod string
		req bool

		vdr = make([]string, 0)
	)

	for _, line := range bytes.Split(c, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 || bytes.HasPrefix(line, []byte("//")) {
			continue
		}

		if bytes.HasPrefix(line, []byte("module ")) {
			fields := bytes.Fields(line)
			if len(fields) >= 2 {
				mod = string(fields[1])
			}
		} else if bytes.HasPrefix(line, []byte("require (")) {
			req = true
			continue
		} else if req && bytes.HasPrefix(line, []byte(")")) {
			req = false
			continue
		} else if req {
			fields := bytes.Fields(line)
			if len(fields) >= 1 {
				vdr = append(vdr, string(fields[0]))
			}
		} else if bytes.HasPrefix(line, []byte("require ")) {
			fields := bytes.Fields(line)
			if len(fields) >= 2 {
				vdr = append(vdr, string(fields[1]))
			}
		}
	}

	return mod, vdr
}

// cleanPkgPath canonicalizes a package import path by normalizing it through
// audmod.CleanPath and then stripping any /vendor/ prefix. In vendor mode,
// PkgPath is already the canonical path and the strip operation is a no-op
// (verified on first run). This function is the single source of truth for
// package paths and is shared by findMod, findPkg, and findModDriver.
//
// The normalization performed by audmod.CleanPath handles redundant path
// elements, trailing separators, and platform-specific path conventions.
// The /vendor/ prefix strip ensures that vendor package paths match the
// canonical import paths used in go.mod require blocks.
//
// Parameters:
//   - pth string: the raw package import path to canonicalize. It may contain
//     redundant path elements, trailing separators, or /vendor/ prefixes.
//
// Returns:
//   - string: the canonicalized package path with /vendor/ prefix stripped
//     and path elements normalized by audmod.CleanPath.
func cleanPkgPath(pth string) string {
	pth, _ = audmod.CleanPath(pth)

	if i := strings.Index(pth, "/vendor/"); i >= 0 {
		pth = pth[i+8:]
	}

	return pth
}

// findModDriver resolves the module attribution for a package loaded by the
// go/packages driver (Mode NeedModule). alk.Module.Path is the exact attribution
// made by the driver (from go.mod or vendor/modules.txt), which replaces the
// prefix matching of findMod. findMod is kept as a fallback for cases without
// a module.
//
// The vendor status is deduced solely from the presence of the go.mod file (fgm):
// a local module is backed by its go.mod, a vendored module exists only via
// vendor/modules.txt (GoMod is empty), without comparison to the main module.
// The file go.mod path declared by the driver is validated on disk with os.Stat
// before any use. When the driver reports a local go.mod for a module that
// Step1 registered as vendored, the module is requalified on the fly: the file
// go.mod path is set on the module, the module is marked as managed by this
// language, and its parsed status is cleared so that the engine re-runs the
// Step1 and Step2 passes in a back-process to align the module before the
// next Step3. The attribution itself is not blocked by the requalification:
// parsing continues with the currently registered module.
//
// Returns:
//   - fnd: true when the driver provides an usable attribution
//   - mid: the registered module ID, 0 if not found in the index
//   - mpt: the module path declared by the driver (canonical)
//
// Parameters:
//   - alk *astgop.Package: the go/packages.Package loaded by x/tools/go/packages
//     with Mode NeedModule. Its Module.Path provides the exact module attribution
//     made by the driver; its PkgPath provides the package import path; its
//     GoMod field provides the go.mod file path for vendor status deduction.
func (o *mdl) findModDriver(alk *astgop.Package) (fnd bool, mid audids.ID, mpt string) {
	if alk == nil || alk.Module == nil || len(alk.Module.Path) < 1 {
		// stdlib or builtin packages at the top level have no module
		// association; fall back to findMod on the caller side and keep
		// mid < 1 so that the caller continues to the next resolution step
		return false, 0, ""
	}

	mpt = cleanPkgPath(alk.Module.Path)

	// control log on first run to verify the vendor↔local cycle: the
	// /vendor/ prefix strip is expected to be a no-op since PkgPath is
	// already canonical in vendor mode
	o.u.Info("[findModDriver] Module.Path=%s PkgPath=%s", alk.Module.Path, alk.PkgPath)

	// Determine vendor status exclusively from the presence of the go.mod
	// file (fgm): a local module has a go.mod, a vendored module only
	// exists via vendor/modules.txt (GoMod field is empty), without
	// comparing to the main module
	var fpm = alk.Module.GoMod
	var req = func(mod audmod.Module) {
		// check and update if necessary the file go.mod path
		// this need to be interpreted after step2 to create ast
		// to this new local module not yet identify
		// and so will do step 1 & step 2 in back-process to align
		// them to next process step3
		if mod.IsVendor() && len(fpm) > 0 {
			mod.SetFile(fpm)
			mod.AddLang(Lang)
			mod.UnSetStatusParsed()
			o.a.ModAdd(mod)
		}
	}

	// The go.mod path declared by the driver is validated on disk before any
	// requalification: a local module is backed by an existing go.mod, and a
	// path that cannot be stated (empty or missing file) disables the
	// vendor-to-local requalification so that the module keeps its state
	if len(fpm) > 0 {
		if _, e := os.Stat(fpm); e != nil {
			fpm = ""
			req = func(mod audmod.Module) {}
		}
	}

	// O(1) probe in the Step1 index: parsing go.mod is the single point
	// where modules are registered, so this lookup is the fastest path
	// to resolve module attribution
	if ids := o.a.SearchID(mpt); ids > 0 {
		if mod := o.a.ModGet(ids); mod != nil && !mod.IsEmpty() {
			req(mod)
			return true, mod.GetID(), mpt
		}
	}

	// candidate ranking: exact match walk over registered modules; no
	// longest-prefix-match is required because the driver's attribution
	// is already exact
	o.a.ModWalk(func(mod audmod.Module) bool {
		if mod == nil || mod.IsEmpty() {
			return true
		}

		if mod.GetMod() == mpt {
			req(mod)
			mid = mod.GetID()
			return false
		}

		return true
	})

	return true, mid, mpt
}

// findMod resolves which Go module a given package path belongs to. It is a
// fallback: the primary module attribution is made by findModDriver from the
// exact alk.Module.Path reported by the go/packages driver (Mode NeedModule);
// findMod is only reached for loaded packages without a driver module
// (stdlib or builtin packages at the top level) or when the driver provides no
// module information.
//
// Resolution steps:
//   - Step 1: O(1) probe in the auditor index via o.a.SearchID. A registered
//     module at this path is returned directly; otherwise, if a package is
//     registered at this path, the module ID of that package is returned.
//   - Step 2: fallback walking all registered modules, selecting the most
//     specific match (longest prefix), with the segment-boundary check
//     delegated to audmod.HasModule.
//   - Step 3: last fallback over the dependency paths declared in go.mod
//     (mdl.l), keeping the longest prefix match, to resolve a module path
//     that is declared but not yet registered in the index.
//
// If no module is found, the zero ID and the cleaned path are returned
// unchanged so that the caller can skip the package with a warning.
//
// Parameters:
//   - pth string: the package import path to resolve. It is first cleaned
//     through cleanPkgPath before any lookup.
//
// Returns:
//   - audids.ID: the module identifier found through O(1) probe, module walk,
//     or go.mod dependency list fallback. Zero if no module could be found.
//   - string: the cleaned package path, unchanged from the input after
//     cleanPkgPath normalization.
func (o *mdl) findMod(pth string) (audids.ID, string) {
	pth = cleanPkgPath(pth)

	// Step 1: exact O(1) lookup in the auditor index for the root module or a
	// registered package at this path
	if ids := o.a.SearchID(pth); ids > 0 {
		if mod := o.a.ModGet(ids); mod != nil && !mod.IsEmpty() {
			o.u.Info("[findMod]Module %d for path %s", mod.GetID(), pth)
			return mod.GetID(), pth
		}
		if pkg := o.a.PkgGet(ids); pkg != nil && !pkg.IsEmpty() {
			o.u.Info("[findMod]Module %d for path %s, package = %s", pkg.GetModId(), pth, pkg.GetPackage())
			return pkg.GetModId(), pth
		}
	}

	// Step 2: fallback -- walk all known modules and select the most specific match
	// (longest prefix). The boundary check is delegated to audmod.HasModule.
	var (
		mid audids.ID
		mpt string
	)

	o.a.ModWalk(func(mod audmod.Module) bool {
		if mod == nil || mod.IsEmpty() {
			return true
		}
		if m := mod.GetMod(); audmod.HasModule(m, pth) && len(m) > len(mpt) {
			mid, mpt = mod.GetID(), m
		}
		return true // scan all modules; select the most specific match (longest prefix)
	})

	if mid > 0 {
		o.u.Info("[findMod]Module %d for path %s", mid, pth)
		return mid, pth
	}

	// Step 3: last fallback -- scan declared but unregistered dependencies for a
	// matching prefix
	for _, mdp := range o.l {
		if !audmod.HasModule(mdp, pth) {
			continue
		}
		if mod := o.a.ModGet(o.a.SearchID(mdp)); mod != nil && !mod.IsEmpty() {
			if len(mdp) > len(mpt) {
				mid, mpt = mod.GetID(), mdp
			}
		}
	}

	if mid > 0 {
		o.u.Info("[findMod]Module %d for path %s into dependencies stack", mid, pth)
		return mid, pth
	}

	return 0, pth
}

// findPkg resolves the module and package identifiers for a given import path.
//
// It first cleans the path through cleanPkgPath (audmod.CleanPath plus the
// /vendor/ prefix strip). If the path is already registered in the auditor
// index, an O(1) probe via o.a.SearchID returns the module ID and package ID
// of the registered package directly. Otherwise findPkg delegates to findMod
// to locate the containing module: when the module is found and its package
// index contains the path, the module ID is returned together with the
// package path derived from the module data, while the package identifier
// remains zero because the package is not yet registered in the index
// (callers that require a package ID must have registered the package
// beforehand during the registration pass). When no module can be found, or
// the module is empty, or the module does not contain the path, findPkg logs
// an error and returns zero IDs together with the cleaned path so that the
// caller can skip the package.
//
// Parameters:
//   - pth: The import path to resolve.
//
// Returns:
//   - audids.ID: The module identifier, or 0 if no module could be found.
//   - audids.ID: The package identifier, or 0 if the package is not in the index.
//   - string: The cleaned import path.
func (o *mdl) findPkg(pth string) (audids.ID, audids.ID, string) {
	var (
		mid audids.ID
		mod audmod.Module
		pkg audpkg.Package
	)

	pth = cleanPkgPath(pth)

	if ids := o.a.SearchID(pth); ids > 0 {
		if pkg = o.a.PkgGet(ids); pkg != nil && !pkg.IsEmpty() {
			o.u.Info("[findPkg]Package %d for path %s, module = %s", pkg.GetID(), pth, pkg.GetMod().GetMod())
			return pkg.GetModId(), pkg.GetID(), pth
		}
	}

	if mid, pth = o.findMod(pth); mid < 1 {
		o.u.Error("[findPkg]Module not found for path %s", pth)
		return 0, 0, pth
	}

	if mod = o.a.ModGet(mid); mod == nil || mod.IsEmpty() {
		o.u.Error("[findPkg]Module %d not found or empty for path %s", mid, pth)
		return 0, 0, pth
	}

	if p, _, k := mod.GetPkg(pth); !k {
		o.u.Error("[findPkg]Module %s (id: %d) found does not contain path %s", mod.GetMod(), mid, pth)
		return 0, 0, pth
	} else {
		return mid, 0, p
	}
}

// resolveImportPath resolves the import path of a package identifier by
// looking up the identifier in the type-checked information stored in the
// AST cache for the given file. It looks up the identifier in the Uses
// map of the type checker result, checks that the object is a PkgName,
// and returns the path of the imported package. If the identifier cannot
// be resolved or the imported path is empty or "C" (CGO), it returns an
// empty string and false.
//
// Parameters:
//   - fs string: the absolute file path used to look up the AST cache entry.
//     It is the key in the s map that provides access to the type checker
//     result.
//   - idt *ast.Ident: the identifier AST node representing a package import.
//     It is looked up in the Uses map of the type checker result to obtain
//     the corresponding types.Object.
//
// Returns:
//   - string: the import path of the package referenced by the identifier,
//     or empty string if resolution fails.
//   - bool: true if the import path was successfully resolved; false if the
//     AST cache entry is missing, the type checker result is unavailable,
//     the identifier is not in the Uses map, the object is not a PkgName,
//     or the imported path is empty or "C".
func (o *mdl) resolveImportPath(fs string, idt *ast.Ident) (string, bool) {
	ach := o.findAST(fs)
	if ach == nil || ach.k == nil || ach.k.TypesInfo == nil {
		return "", false
	}

	obj := ach.k.TypesInfo.Uses[idt]
	if obj == nil {
		return "", false
	}

	pn, k := obj.(*types.PkgName)
	if !k {
		return "", false
	}

	p := pn.Imported().Path()
	if p == "" || p == "C" {
		return "", false
	}

	return p, true
}

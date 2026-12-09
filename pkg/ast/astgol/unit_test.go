//go:build test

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
	"go/ast"
	"path/filepath"
	"strings"
	"testing"

	audtps "github.com/nabbar/auditor/pkg/data/types"
	astgop "golang.org/x/tools/go/packages"
)

// TestWBFindModFindPkg verifies the findMod/findPkg fallback resolution over the registered module list, including unknown paths.
func TestWBFindModFindPkg(t *testing.T) {
	fx := loadWBFixture(t)
	fx.o.l = []string{"go.example.com/m", "go.example.com/x"}

	mid, pth := ExportFindMod(fx.o, "go.example.com/m/sub")
	wbTrue(t, mid > 0, "findMod must resolve the local module")
	wbEqual(t, pth, "go.example.com/m/sub")

	_, pth = ExportFindMod(fx.o, "go.example.com/unknown")
	wbTrue(t, len(pth) == 0 || pth == "go.example.com/unknown", "unknown module path passes through")

	mid, pid, pth := ExportFindPkg(fx.o, "go.example.com/x/y")
	wbTrue(t, mid > 0, "findPkg must resolve the dep module")
	wbEqual(t, pid, fx.pDep.GetID())
	wbEqual(t, pth, "go.example.com/x/y")
}

// TestWBSrcAndToolsHelpers verifies the src/tools helpers: accessors, setMod/getMod, getFileSrc/getSrc caching, getPosition, getCacheFile and listAST.
func TestWBSrcAndToolsHelpers(t *testing.T) {
	fx := loadWBFixture(t)
	ctx := context.Background()

	// file accessors need o.d/o.f
	fx.o.d = fx.dir
	fx.o.f = "go.mod"
	file, dir, full := ExportAccessors(fx.o)
	wbEqual(t, file, "go.mod")
	wbEqual(t, dir, fx.dir)
	wbEqual(t, full, filepath.Join(fx.dir, "go.mod"))

	// setMod/getMod/getModId round trip through the manager
	m := fx.mgr.ModGet(fx.pLocal.GetModId())
	gotMod, gotID := ExportSetGetMod(fx.o, m.GetID())
	wbTrue(t, gotID == m.GetID(), "getModId must return the set id")
	wbTrue(t, gotMod != nil && gotMod.GetMod() == "go.example.com/m", "getMod must resolve through the linker")

	// getFileSrc reads and caches a file
	b, err := ExportGetFileSrc(fx.o, fx.fs)
	wbNoErr(t, err)
	wbTrue(t, strings.Contains(string(b), "package main"), "main.go content expected")

	// getSrc extracts the source of a node
	fn := wbFindFunc(t, fx.afs, "f")
	src, err := ExportGetSrc(fx.o, ctx, fx.fs, fx.afs, fn)
	wbNoErr(t, err)
	wbTrue(t, strings.Contains(string(src), "func f("), "func f source expected")

	// getPosition returns the byte offsets (start, end) of the node
	start, end := ExportGetPosition(fx.o, fx.afs, fn)
	wbTrue(t, start > 0 && end > start, "position offsets must be positive and ordered")
	wbTrue(t, !ExportIsExportedNode(nil), "nil handled")
	_, _ = ExportGetPosition(fx.o, nil, nil) // (-1, -1) on nil

	// GenDecl with a doc comment: the doc extends the start offset
	var gd *ast.GenDecl
	ast.Inspect(fx.afs, func(n ast.Node) bool {
		if g, ok := n.(*ast.GenDecl); ok && g.Doc != nil {
			gd = g
			return false
		}
		return true
	})
	if gd == nil {
		t.Fatal("documented GenDecl not found")
	}
	gStart, _ := ExportGetPosition(fx.o, fx.afs, gd)
	bareStart, _ := ExportGetPosition(fx.o, fx.afs, gd.Specs[0])
	wbTrue(t, gStart <= bareStart, "doc comment must extend the start offset")

	// getCacheFile on a cached source file
	cb, err := ExportGetCacheFile(fx.o, ctx, fx.fs)
	wbNoErr(t, err)
	wbTrue(t, len(cb) > 0, "cache file must return content")

	// listAST exposes the cached files
	paths := ExportListAST(fx.o)
	wbTrue(t, len(paths) == 2, "both fixture files must be cached")
}

// TestWBFindModDriverAndCleanPkgPath verifies findModDriver attribution via alk.Module.Path and cleanPkgPath vendor-prefix stripping.
func TestWBFindModDriverAndCleanPkgPath(t *testing.T) {
	fx := loadWBFixture(t)
	fx.o.l = []string{"go.example.com/m", "go.example.com/x"}

	fnd, mid, mpt := ExportFindModDriver(fx.o, fx.lpkg)
	wbTrue(t, fnd, "driver must find the module of the loaded package")
	wbTrue(t, mid > 0, "module id must be non-zero")
	wbEqual(t, mpt, "go.example.com/m")

	wbEqual(t, ExportCleanPkgPath("go.example.com/m/vendor/x"), "x")
	wbEqual(t, ExportCleanPkgPath("go.example.com/m"), "go.example.com/m")
}

// TestWBFindPkgAndGetPackage verifies findPkg on unknown/module-root/dep paths and getPackage Goroot skip plus dependency resolution.
func TestWBFindPkgAndGetPackage(t *testing.T) {
	fx := loadWBFixture(t)
	fx.o.l = []string{"go.example.com/m", "go.example.com/x"}

	// unknown path: module not found
	mid, pid, _ := ExportFindPkg(fx.o, "go.example.com/unknown/pkg")
	wbEqual(t, mid, 0)
	wbEqual(t, pid, 0)

	// the module root path resolves to the stored local package
	mid, pid, pth := ExportFindPkg(fx.o, "go.example.com/m")
	wbTrue(t, mid > 0, "local module must be found")
	wbEqual(t, pid, fx.pLocal.GetID())
	wbEqual(t, pth, "go.example.com/m")

	// getPackage: stdlib is skipped as GoRoot (nil, true), unknown returns
	// (nil, false), dep resolves as (pkg, false)
	p, isr := ExportGetPackage(fx.o, fx.fs, "go/ast")
	wbTrue(t, p == nil && isr, "stdlib must be skipped as GoRoot (nil, true)")
	p, isr = ExportGetPackage(fx.o, fx.fs, "go.example.com/unknown")
	wbTrue(t, p == nil && !isr, "unknown must be (nil, false)")
	p, isr = ExportGetPackage(fx.o, fx.fs, "go.example.com/x/y")
	if isr || p == nil || p.GetID() != fx.pDep.GetID() {
		t.Fatalf("dep package must resolve as (pkg, false), got %v (isGoRoot=%v)", p, isr)
	}
}

// TestWBFindModDriverFallback verifies that findModDriver reports fnd=false when the package carries no module info or is nil.
func TestWBFindModDriverFallback(t *testing.T) {
	fx := loadWBFixture(t)
	fx.o.l = []string{"go.example.com/m"}

	// package without module info: no driver attribution, the caller falls
	// back to findMod (covered in TestWBFindModFindPkg)
	bare := *fx.lpkg
	bare.Module = nil
	fnd, mid, mpt := ExportFindModDriver(fx.o, &bare)
	wbTrue(t, !fnd, "no module info must report fnd=false")
	wbEqual(t, mid, 0)
	wbEqual(t, mpt, "")

	// nil package
	fnd, mid, _ = ExportFindModDriver(fx.o, nil)
	wbTrue(t, !fnd && mid == 0, "nil package must report fnd=false")
}

// TestWBFindModDriverRequalification is the E1 complementary test: the
// vendor→local requalification branch of findModDriver (SetFile + AddLang +
// UnSetStatusParsed + ModAdd, triggered when the indexed module IsVendor and
// the driver declares an existing go.mod) must fire, and must stay neutralized
// when the declared go.mod path does not exist on disk.
func TestWBFindModDriverRequalification(t *testing.T) {
	// --- main case: the dep module has a go.mod on disk -> requalification ---
	fx := loadWBFixture(t)
	fx.o.l = []string{"go.example.com/m", "go.example.com/x"}

	// the dep module is registered without go.mod file: vendor by deduction
	depID := fx.pDep.GetModId()
	dep := fx.mgr.ModGet(depID)
	if dep == nil {
		t.Fatal("dep module not found in the manager")
	}
	wbTrue(t, dep.IsVendor(), "module without go.mod file must be vendor by deduction")
	dep.SetStatusVendor()
	dep.SetStatusParsed()
	fx.mgr.ModAdd(dep)

	fgm := filepath.Join(fx.dir, "x", "go.mod") // written by loadWBFixture
	alk := &astgop.Package{
		PkgPath: "go.example.com/x/y",
		Module:  &astgop.Module{Path: "go.example.com/x", GoMod: fgm},
	}

	fnd, mid, mpt := ExportFindModDriver(fx.o, alk)
	wbTrue(t, fnd, "driver attribution must succeed")
	wbEqual(t, mid, depID)
	wbEqual(t, mpt, "go.example.com/x")

	mod := fx.mgr.ModGet(mid)
	wbEqual(t, mod.GetFile(), fgm) // SetFile effective
	wbTrue(t, !mod.IsVendor(), "requalified module must be local (fgm non-empty)")
	wbTrue(t, !mod.IsStatusParsed(), "parsed bit must be cleared for the back-process")
	wbTrue(t, containsStr(mod.GetLang(), Lang), "AddLang must have recorded the language")

	// --- counter-case: declared go.mod absent on disk -> no requalification ---
	fx2 := loadWBFixture(t)
	fx2.o.l = []string{"go.example.com/m", "go.example.com/x"}

	dep2 := fx2.mgr.ModGet(fx2.pDep.GetModId())
	dep2.SetStatusVendor()
	dep2.SetStatusParsed()
	fx2.mgr.ModAdd(dep2)

	bad := &astgop.Package{
		PkgPath: "go.example.com/x/y",
		Module:  &astgop.Module{Path: "go.example.com/x", GoMod: filepath.Join(fx2.dir, "x", "absent.go.mod")},
	}

	fnd, mid, mpt = ExportFindModDriver(fx2.o, bad)
	wbTrue(t, fnd, "attribution is not blocked by the failed requalification")
	wbTrue(t, mid > 0, "module id must be resolved")
	wbEqual(t, mpt, "go.example.com/x")

	mod = fx2.mgr.ModGet(mid)
	wbTrue(t, mod.IsVendor(), "module must stay vendor when the go.mod path is absent")
	wbEqual(t, mod.GetFile(), "")
	wbTrue(t, mod.IsStatusParsed(), "parsed bit must be unchanged")
}

// TestWBResolveImportPathAliasCollision is the E2 complementary test: when an
// alias equals the final path segment of ANOTHER non-aliased import of the
// same file, the exact resolution via TypesInfo.Uses must win and the AST
// fallback loop must never attribute the wrong path.
func TestWBResolveImportPathAliasCollision(t *testing.T) {
	fx := loadWBFixture(t,
		wbFile{rel: "collision.go", content: fixtureCollisionWB},
		wbFile{rel: filepath.Join("x", "al", "al.go"), content: fixtureCollisionAlWB},
	)
	if fx.colFs == "" || fx.colAfs == nil {
		t.Fatal("collision.go fixture file not loaded")
	}
	ctx := context.Background()

	// case 1: exact resolution returns the canonical path of the aliased
	// import, never the colliding non-aliased one
	sel := wbFindSelector(t, fx.colAfs, "al", "T")
	pth, ok := ExportResolveImportPath(fx.o, fx.colFs, sel.X.(*ast.Ident))
	wbTrue(t, ok, "alias al must resolve through TypesInfo.Uses")
	wbEqual(t, pth, "go.example.com/x/y") // never "go.example.com/x/al"

	// case 2: getParams records the canonical path in Params.Package and keeps
	// the alias in the type string (O2), without consulting the fallback
	fn := wbFindFunc(t, fx.colAfs, "h")
	if fn.Type == nil || fn.Type.Params == nil || len(fn.Type.Params.List) != 1 {
		t.Fatal("h must have exactly 1 param")
	}
	prm, _, err := ExportGetParams(fx.o, ctx, fx.pLocal.GetID(), fx.colFs, fx.colAfs, "h", fn.Type.Params.List[0])
	wbNoErr(t, err)
	wbEqual(t, len(prm), 1)
	wbEqual(t, prm[0].GetPackage(), "go.example.com/x/y") // never "go.example.com/x/al"
	_, ts := prm[0].GetType()
	wbEqual(t, ts, "al.T") // alias preserved in the representation (O2)

	// case 3: parseExprFromImports stays silent on the non-stdlib selector
	// (ok=false) and the fallback loop is never consulted once
	// resolveImportPath has tranched
	code, str, ok := ExportParseExprFromImports(fx.o, fx.colFs, sel)
	wbTrue(t, !ok, "non-Goroot selector must not be claimed by parseExprFromImports")
	wbEqual(t, code, audtps.EntryNone)
	wbEqual(t, str, "")
}

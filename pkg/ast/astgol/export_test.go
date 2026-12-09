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

// export_test.go (white-box): exports the private helpers of the package so
// the test binary can exercise them. The fixture loader lives in
// helper2_test.go.

import (
	"context"
	"go/ast"
	"testing"

	audent "github.com/nabbar/auditor/pkg/data/entry"
	audids "github.com/nabbar/auditor/pkg/data/id"
	auddbm "github.com/nabbar/auditor/pkg/data/manager"
	audmod "github.com/nabbar/auditor/pkg/data/mod"
	audprm "github.com/nabbar/auditor/pkg/data/params"
	audpkg "github.com/nabbar/auditor/pkg/data/pkg"
	audtps "github.com/nabbar/auditor/pkg/data/types"
	auduxi "github.com/nabbar/auditor/pkg/uxi"
	astgop "golang.org/x/tools/go/packages"
)

// ---- exported wrappers around private methods/functions ----

// ExportNewMdl builds a bare *mdl for tests, with the handler map wired like
// GetAST does.
func ExportNewMdl(u auduxi.Manager, a *auddbm.Linker) *mdl {
	m := &mdl{
		u: u,
		a: a,
		c: make(map[string][]byte),
		s: make(map[string]astCache),
	}
	m.h = map[audtps.CodeType]map[bool]func(context.Context, audids.ID, string, *ast.File, ast.Node){
		audtps.EntryFunction:  {false: m.setFunc, true: m.updFunc},
		audtps.EntryStruct:    {false: m.setStruct, true: m.updStruct},
		audtps.EntryInterface: {false: m.setInterface, true: m.updInterface},
		audtps.EntryPrimitive: {false: m.setPrimitive, true: m.updPrimitive},
		audtps.EntryCustom:    {false: m.setCustom, true: m.updCustom},
		audtps.EntryConstant:  {false: m.setConstant, true: m.updConstant},
		audtps.EntryVariable:  {false: m.setVariable, true: m.updVariable},
	}
	return m
}

// ExportAddAST exposes (*mdl).addAST.
func ExportAddAST(o *mdl, path string, pkg audids.ID, afs *ast.File, alk *astgop.Package) {
	o.addAST(path, pkg, afs, alk)
}

// ExportFindAST exposes (*mdl).findAST without leaking the private astCache type.
func ExportFindAST(o *mdl, fs string) (afs *ast.File, alk *astgop.Package, ok bool) {
	if c := o.findAST(fs); c != nil {
		return c.a, c.k, true
	}
	return nil, nil, false
}

// ExportResolveImportPath exposes (*mdl).resolveImportPath.
func ExportResolveImportPath(o *mdl, fs string, idt *ast.Ident) (string, bool) {
	return o.resolveImportPath(fs, idt)
}

// ExportResolveRootIdent exposes (*mdl).resolveRootIdent.
func ExportResolveRootIdent(o *mdl, ctx context.Context, expr ast.Expr) *ast.Ident {
	return o.resolveRootIdent(ctx, expr)
}

// ExportResolveBaseTypeExpr exposes (*mdl).resolveBaseTypeExpr.
func ExportResolveBaseTypeExpr(o *mdl, expr ast.Expr) ast.Expr {
	return o.resolveBaseTypeExpr(expr)
}

// ExportGuessPkgName exposes (*mdl).guessPkgName.
func ExportGuessPkgName(o *mdl, pth string) string {
	return o.guessPkgName(pth)
}

// ExportParseExprCode exposes (*mdl).parseExprCode.
func ExportParseExprCode(o *mdl, ctx context.Context, fs string, expr ast.Expr) (audtps.CodeType, string, bool) {
	return o.parseExprCode(ctx, fs, expr)
}

// ExportParseExprFromImports exposes (*mdl).parseExprFromImports.
func ExportParseExprFromImports(o *mdl, fs string, expr ast.Expr) (audtps.CodeType, string, bool) {
	return o.parseExprFromImports(fs, expr)
}

// ExportParseExprTypeFromExpr exposes (*mdl).parseExprTypeFromExpr.
func ExportParseExprTypeFromExpr(o *mdl, ctx context.Context, fs string, expr ast.Expr) (audtps.CodeType, string, bool) {
	return o.parseExprTypeFromExpr(ctx, fs, expr)
}

// ExportParseValueSpecType exposes (*mdl).parseValueSpecType.
func ExportParseValueSpecType(o *mdl, ctx context.Context, fs string, afs *ast.File, vs *ast.ValueSpec) (audtps.CodeType, string, bool) {
	return o.parseValueSpecType(ctx, fs, afs, vs)
}

// ExportGetInheritedValueSpec exposes (*mdl).getInheritedValueSpec.
func ExportGetInheritedValueSpec(o *mdl, afs *ast.File, vs *ast.ValueSpec) (ast.Expr, []ast.Expr) {
	return o.getInheritedValueSpec(afs, vs)
}

// ExportIsTypeParam exposes (*mdl).isTypeParam.
func ExportIsTypeParam(o *mdl, afs *ast.File, idt *ast.Ident) bool {
	return o.isTypeParam(afs, idt)
}

// ExportGetParams exposes (*mdl).getParams.
func ExportGetParams(o *mdl, ctx context.Context, pkg audids.ID, fs string, afs *ast.File, en string, p *ast.Field) (map[int]audprm.Params, []audent.Entry, error) {
	return o.getParams(ctx, pkg, fs, afs, en, p)
}

// ExportGetDepend exposes (*mdl).getDepend.
func ExportGetDepend(o *mdl, ctx context.Context, fs string, afs *ast.File, fun *ast.SelectorExpr) audent.Entry {
	return o.getDepend(ctx, fs, afs, fun)
}

// ExportGetLocDepend exposes (*mdl).getLocDepend.
func ExportGetLocDepend(o *mdl, ctx context.Context, fs string, pki audids.ID, exp ast.Expr) audent.Entry {
	return o.getLocDepend(ctx, fs, pki, exp)
}

// ExportGetLocTypeDepend exposes (*mdl).getLocTypeDepend.
func ExportGetLocTypeDepend(o *mdl, ctx context.Context, fs string, pki audids.ID, idt *ast.Ident) audent.Entry {
	return o.getLocTypeDepend(ctx, fs, pki, idt)
}

// ExportGetTypeDepend exposes (*mdl).getTypeDepend.
func ExportGetTypeDepend(o *mdl, ctx context.Context, fs string, afs *ast.File, pki audids.ID, expr ast.Expr) []audent.Entry {
	return o.getTypeDepend(ctx, fs, afs, pki, expr)
}

// ExportGetMethodValueEntry exposes (*mdl).getMethodValueEntry.
func ExportGetMethodValueEntry(o *mdl, fs string, sel *ast.SelectorExpr) audent.Entry {
	return o.getMethodValueEntry(fs, sel)
}

// ExportGetPackage exposes (*mdl).getPackage.
func ExportGetPackage(o *mdl, fs, pth string) (audpkg.Package, bool) {
	return o.getPackage(fs, pth)
}

// ExportParseGoMod exposes (*mdl).parseGoMod.
func ExportParseGoMod(o *mdl, c []byte) (string, []string) {
	return o.parseGoMod(c)
}

// ExportFindMod exposes (*mdl).findMod.
func ExportFindMod(o *mdl, pth string) (audids.ID, string) {
	return o.findMod(pth)
}

// ExportFindPkg exposes (*mdl).findPkg.
func ExportFindPkg(o *mdl, pth string) (audids.ID, audids.ID, string) {
	return o.findPkg(pth)
}

// ExportFindModDriver exposes (*mdl).findModDriver.
func ExportFindModDriver(o *mdl, alk *astgop.Package) (bool, audids.ID, string) {
	return o.findModDriver(alk)
}

// ExportCleanPkgPath exposes the package-level cleanPkgPath.
func ExportCleanPkgPath(pth string) string {
	return cleanPkgPath(pth)
}

// ExportParseFile exposes (*mdl).parseFile.
func ExportParseFile(o *mdl, ctx context.Context, pkg audids.ID, fs string, afs *ast.File) error {
	return o.parseFile(ctx, pkg, fs, afs)
}

// ExportProcessNode exposes (*mdl).processNode.
func ExportProcessNode(o *mdl, ctx context.Context, pkg audids.ID, fs string, afs *ast.File, node ast.Node, isUpdate bool) {
	o.processNode(ctx, pkg, fs, afs, node, isUpdate)
}

// ExportIsExportedNode exposes isExportedNode.
func ExportIsExportedNode(node ast.Node) bool {
	return isExportedNode(node)
}

// ExportNormalizeTypeSpecCode exposes (*mdl).normalizeTypeSpecCode.
func ExportNormalizeTypeSpecCode(o *mdl, tpc audtps.CodeType, ts *ast.TypeSpec) audtps.CodeType {
	return o.normalizeTypeSpecCode(tpc, ts)
}

// ExportGetFileSrc exposes (*mdl).getFileSrc.
func ExportGetFileSrc(o *mdl, path string) ([]byte, error) {
	return o.getFileSrc(path)
}

// ExportGetSrc exposes (*mdl).getSrc.
func ExportGetSrc(o *mdl, ctx context.Context, path string, afs *ast.File, adc ast.Node) ([]byte, error) {
	return o.getSrc(ctx, path, afs, adc)
}

// ExportGetCacheFile exposes (*mdl).getCacheFile.
func ExportGetCacheFile(o *mdl, ctx context.Context, pth string) ([]byte, error) {
	return o.getCacheFile(ctx, pth)
}

// ExportGetPosition exposes (*mdl).getPosition.
func ExportGetPosition(o *mdl, afs *ast.File, adc ast.Node) (int, int) {
	return o.getPosition(afs, adc)
}

// ExportAccessors exposes the file/path accessors and the module state helpers.
func ExportAccessors(o *mdl) (file, dir, full string) {
	return o.getFileName(), o.getDirWork(), o.getFilePath()
}

// ExportSetGetMod exposes setMod/getMod/getModId.
func ExportSetGetMod(o *mdl, id audids.ID) (audmod.Module, audids.ID) {
	o.setMod(id)
	m := o.getMod()

	if m != nil {
		return m, m.GetID()
	}

	return m, 0
}

// ExportListAST exposes (*mdl).listAST without leaking astCache.
func ExportListAST(o *mdl) (paths []string) {
	for p := range o.listAST() {
		paths = append(paths, p)
	}
	return paths
}

// ExportSetUxi replaces the uxi manager of the mdl (log capture in tests).
func ExportSetUxi(o *mdl, u auduxi.Manager) { o.u = u }

// ExportGetUxi returns the current uxi manager of the mdl.
func ExportGetUxi(o *mdl) auduxi.Manager { return o.u }

// ExportWBFile is an extra fixture file (path relative to the module dir, content).
type ExportWBFile struct {
	Rel     string
	Content string
}

// ExportWBFixture exposes the pieces of the white-box fixture needed by
// black-box tests: the module dir, the loaded files, the manager, the linker,
// the packages and the mdl under test.
type ExportWBFixture struct {
	Dir      string
	Fs       string // absolute path of main.go
	Afs      *ast.File
	AliasFs  string // absolute path of alias.go
	AliasAfs *ast.File
	Mgr      auddbm.Manager
	Lnk      *auddbm.Linker
	PLocal   audpkg.Package
	PDep     audpkg.Package
	O        *mdl
}

// ExportLoadWBFixture builds the white-box fixture module (optionally with
// extra files) and returns its exported view for black-box tests.
func ExportLoadWBFixture(t *testing.T, extra ...ExportWBFile) *ExportWBFixture {
	files := make([]wbFile, 0, len(extra))
	for _, f := range extra {
		files = append(files, wbFile{rel: f.Rel, content: f.Content})
	}
	fx := loadWBFixture(t, files...)
	return &ExportWBFixture{
		Dir:      fx.dir,
		Fs:       fx.fs,
		Afs:      fx.afs,
		AliasFs:  fx.aliasFs,
		AliasAfs: fx.aliasAfs,
		Mgr:      fx.mgr,
		Lnk:      fx.o.a,
		PLocal:   fx.pLocal,
		PDep:     fx.pDep,
		O:        fx.o,
	}
}

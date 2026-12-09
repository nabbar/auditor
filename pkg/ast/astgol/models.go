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
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	audids "github.com/nabbar/auditor/pkg/data/id"
	auddbm "github.com/nabbar/auditor/pkg/data/manager"
	audmod "github.com/nabbar/auditor/pkg/data/mod"
	audpkg "github.com/nabbar/auditor/pkg/data/pkg"
	audtps "github.com/nabbar/auditor/pkg/data/types"
	auduxi "github.com/nabbar/auditor/pkg/uxi"
	semtps "github.com/nabbar/golib/semaphore/types"
	astgop "golang.org/x/tools/go/packages"
)

// astCache holds the parsed AST and the package identifier for a single
// Go source file. It is used to cache the result of AST parsing so that
// the same file does not need to be parsed multiple times during the
// four-step pipeline. The cache is keyed by the absolute file path in
// the mdl.s map.
type astCache struct {
	// p is the package identifier (audids.ID) that owns this AST node.
	p audids.ID

	// a is the parsed AST file node produced by go/parser. It contains the
	// declarations, object declarations, and file-level metadata for this
	// source file. It is the primary data structure walked during Step4
	// dependency resolution.
	a *ast.File

	// k is the go/packages.Package that was loaded by x/tools/go/packages.
	// It provides access to the type checker result (TypesInfo), which
	// contains type-checked information about all declarations and uses
	// in the file. This is essential for resolving type references across
	// package boundaries during global dependency resolution.
	k *astgop.Package
}

// mdl is the core data structure for the Go module AST parser.
//
// It holds all state required for the four-step parsing pipeline: module
// discovery, vendor package parsing, local package parsing, and global
// dependency resolution. The mdl struct implements the astgen.AST interface
// and manages the full lifecycle of AST processing for Go modules.
//
// The four steps must be called in order: Step1 initializes the module by
// reading go.mod and discovering dependencies; Step2 parses vendor packages;
// Step3 parses local packages; Step4 performs global dependency resolution
// across all cached ASTs. Each step depends on the previous ones having
// completed successfully.
//
// Thread safety is provided by the sync.RWMutex field, which protects
// concurrent access to the caches and the mutable state guarded by x.
type mdl struct {
	// x is a read-write mutex that protects the mutable fields it guards. It is
	// locked during write operations and allows concurrent read access during
	// AST traversal and dependency resolution. The vendor module list (l) is
	// written during Step1 and read during package parsing without the mutex;
	// those phases are sequential in the current pipeline.
	x sync.RWMutex

	// u is the UXI Manager instance used for logging, progress reporting,
	// and user interaction. It provides structured logging, progress bars,
	// and error reporting throughout the parsing pipeline.
	u auduxi.Manager

	// a is the AST manager (Linker) that handles collections of AST elements,
	// modules, and packages. It manages the global index of parsed modules
	// and packages, providing O(1) lookup by ID and walking capabilities
	// for module and package discovery.
	a *auddbm.Linker

	// d is the absolute directory path where the Go module files are located.
	// This is the root directory of the module being parsed, containing the
	// go.mod file and all source files.
	d string

	// f is the basename of the go.mod file being parsed. It is typically
	// "go.mod" but may vary in some configurations.
	f string

	// m is a closure that retrieves the parsed module information once Step1
	// has completed. It returns the audmod.Module instance that was registered
	// in the AST manager during module initialization. Before Step1 completes,
	// this function returns nil.
	m func() audmod.Module

	// l is the ordered list of module paths discovered in go.mod. The first
	// element is always the root module path. Subsequent elements are the
	// module paths of vendor dependencies listed in the require blocks.
	// This list is used during Step2 to construct vendor package patterns
	// and during findMod as a last fallback for module resolution.
	l []string

	// c is a source code cache keyed by absolute file path. It stores the
	// raw file contents ([]byte) to avoid repeated file system reads during
	// the parsing pipeline. The cache is populated by getSrc (which delegates
	// uncached reads to getFileSrc) and cleared by Close.
	c map[string][]byte

	// s is the AST cache keyed by absolute file path. It stores the parsed
	// AST file node (*ast.File) and the associated go/packages.Package for
	// each source file. The cache is populated during Step2 and Step3 and
	// is the primary data source for Step4 dependency resolution.
	s map[string]astCache

	// h is a handler map that associates type-specific processing functions
	// with code types (audtps.CodeType). The inner map selects the handler
	// based on the processing pass: the false key holds the "set" handlers
	// (e.g. setFunc, setStruct, setInterface), which create and register
	// entries during the package parsing passes of Step2 and Step3; the true
	// key holds the "update" handlers (e.g. updFunc, updStruct), which
	// resolve cross-file and cross-package dependencies during the global
	// resolution pass of Step4. Each handler function receives the context,
	// package ID, file path, AST file, and the AST node to process.
	h map[audtps.CodeType]map[bool]func(context.Context, audids.ID, string, *ast.File, ast.Node)
}

// Close implements io.Closer. It clears the source code cache, resets the module
// retrieval function, and zeroes the filename and directory fields to prevent
// memory leaks and dangling references after AST processing is complete.
//
// Close should be called when the parser is no longer needed to release
// resources held by the source code cache and AST cache. After Close
// is called, the parser instance should not be reused.
func (o *mdl) Close() error {
	o.x.Lock()
	defer o.x.Unlock()

	o.h = nil
	o.s = nil
	o.c = nil
	o.m = nil
	o.f = ""
	o.d = ""

	return nil
}

// GetFile returns the filename of the go.mod file being parsed. It
// delegates to getFileName, which returns the basename of the go.mod
// file associated with this parser instance.
//
// Returns:
//   - string: the basename of the go.mod file (e.g., "go.mod").
//     This is the filename component extracted from the module's file path.
func (o *mdl) GetFile() string {
	return o.getFileName()
}

// GetDirectory returns the absolute directory path where the go.mod
// file is located. It delegates to getDirWork, which returns the root
// directory of the module being parsed.
//
// Returns:
//   - string: the absolute directory path containing the go.mod file.
//     This is the root working directory of the Go module being parsed.
func (o *mdl) GetDirectory() string {
	return o.getDirWork()
}

// GetFullPath returns the absolute path to the go.mod file being
// parsed. It delegates to getFilePath, which combines the directory
// path and filename into a single absolute path.
//
// Returns:
//   - string: the absolute file path to the go.mod file, combining the
//     directory path and the filename into a single path string.
func (o *mdl) GetFullPath() string {
	return o.getFilePath()
}

// Step1 initializes the module by reading go.mod, parsing the module name,
// and registering it in the AST manager. It registers the root module as
// parsed with the vendor resolution phase completed, and registers or
// merges each dependency listed in go.mod: the registered dependencies are
// marked as managed by this language, as parsed, and with the vendor
// resolution phase completed, and the dependencies that are not registered
// yet (no file and not vendored) are skipped with a warning.
//
// Step1 performs the following operations in order:
//  1. Prepares the vendor directory by running go mod tidy, go mod download
//     all, and go mod vendor (via initVendor).
//  2. Reads the go.mod file contents and caches them.
//  3. Parses the module name and dependency list from go.mod.
//  4. Registers the root module in the AST manager, marks it as parsed, and
//     sets its vendor resolution phase as completed.
//  5. Registers or merges each dependency of go.mod with the AST manager:
//     the registered dependencies are marked as managed by this language,
//     as parsed, and with the vendor resolution phase completed, and the
//     dependencies that are not registered yet are skipped with a warning.
//
// Step1 must be called before any other Step method. It returns an error
// if the module cannot be found in go.mod or if vendor preparation fails.
//
// Parameters:
//   - ctx: the context for cancellation checks. This function does not
//     currently use the context for cancellation since the work is
//     relatively quick (reading go.mod and registering the module).
//
// Returns:
//   - error: nil on success; an error if vendor preparation fails,
//     the go.mod file cannot be read, or the module name cannot be
//     parsed from go.mod.
func (o *mdl) Step1(_ context.Context) error {
	var (
		e error
		c []byte
		n string
		l []string
		m audmod.Module
		i audids.ID

		of = o.getFileName()
		op = o.getFilePath()
	)

	if e = o.initVendor(o.u); e != nil {
		return e
	}

	if c, e = o.getFileSrc(op); e != nil {
		return e
	}

	n, l = o.parseGoMod(c)
	if len(n) == 0 {
		return fmt.Errorf("module not found in go.mod file %s", of)
	}

	m = o.a.ModNew(n, op)

	if m == nil || m.IsEmpty() {
		return errors.New("module cannot be registered")
	}

	i = m.GetID()

	m.AddLang(Lang)
	m.SetStatusParsed()
	m.SetStatusVendor()
	m.UnSetStatusOutdated()

	o.a.ModAdd(m)
	o.setMod(i)

	o.u.Info("[Path: %s] added new module: '%s'", op, m.GetMod())

	n = o.getMod().GetMod()
	o.l = make([]string, 0, len(l)+1)
	o.l = append(o.l, m.GetMod())

	for _, p := range l {
		if len(p) < 1 {
			continue
		}

		if audmod.HasModule(n, p) {
			continue
		}

		m = o.a.ModNewOrMerge(p, "")

		if m == nil || m.IsEmpty() {
			o.u.Warning("[Path: %s] module not registered (no file, not vendored), skipped: '%s'", op, p)
			continue
		}

		o.u.Info("[Path: %s] new or get vendor module: '%s'", op, m.GetMod())

		m.AddLang(Lang)
		m.SetStatusParsed()
		m.SetStatusVendor()
		m.UnSetStatusOutdated()

		o.l = append(o.l, m.GetMod())
	}

	return nil
}

// Step2 parses vendor packages within the module. It walks the vendor
// packages, loads them via x/tools/go/packages, registers each package
// in the AST manager, and processes every file concurrently.
//
// Step1 must be called successfully before invoking this method. Step2
// delegates to parsePackage with isVendor set to true, which restricts
// package loading to the vendor directory paths discovered during Step1.
//
// If no vendor dependencies were discovered in Step1, this method returns
// nil without performing any work.
//
// Parameters:
//   - ctx: the context for cancellation checks. This function does not
//     currently use the context for cancellation since it delegates
//     cancellation handling to parsePackage.
//
// Returns:
//   - error: nil on success; an error if the module was not initialized
//     (Step1 was not called) or if parsePackage encounters an error while
//     loading vendor packages.
func (o *mdl) Step2(_ context.Context) error {
	var mod = o.getMod()

	// Validate that module has been initialized before attempting package parsing
	if mod == nil || mod.IsEmpty() {
		return errors.New("module not initialized, call Step1 before other Step")
	}

	return o.parsePackage(o.u, true)
}

// Step3 parses local (non-vendor) packages within the module. It uses
// the same approach as Step2 but for local packages in the module root.
//
// Step1 and Step2 must be called successfully before invoking this method.
// Step3 delegates to parsePackage with isVendor set to false, which loads
// all packages under the module root using the ./... pattern.
//
// Parameters:
//   - ctx: the context for cancellation checks. This function does not
//     currently use the context for cancellation since it delegates
//     cancellation handling to parsePackage.
//
// Returns:
//   - error: nil on success; an error if parsePackage encounters an error
//     while loading local (non-vendor) packages.
func (o *mdl) Step3(_ context.Context) error {
	return o.parsePackage(o.u, false)
}

// Step4 performs global dependency resolution across all cached ASTs
// by walking every declaration in each cached file.
//
// Step4 walks every declaration in each cached AST file and resolves
// type references across package boundaries. It processes FuncDecl and
// GenDecl nodes concurrently using a semaphore-based worker pool to
// limit concurrency. Each worker is assigned to process a single
// declaration and signals completion via the progress bar.
//
// Step4 requires that Step2 and Step3 have been called successfully
// on the same parser instance so that the AST cache is populated.
// If the AST cache is empty, Step4 returns nil with a warning.
//
// Panics during declaration processing are recovered and logged, allowing
// the pipeline to continue processing remaining declarations.
//
// Parameters:
//   - ctx: the context for cancellation checks during declaration
//     processing. Workers check the context before processing each
//     declaration and stop if cancelled.
//
// Returns:
//   - error: nil on success; an error if the context is cancelled during
//     processing. If no cached AST files exist, returns nil with a warning.
func (o *mdl) Step4(_ context.Context) error {
	var lst = o.listAST()

	if len(lst) < 1 {
		o.u.Warning("[Step 4] No cached AST found: nothing to update. Check that Step2/Step3 ran on the same parser instance before Step4.")
		return nil
	}

	var nbr = 0
	for _, l := range lst {
		nbr += len(l.a.Decls)
	}

	o.u.Info("[Step 4] Starting global dependency resolution across cached ASTs")

	var bar = o.u.NewBar("Updating Files Entries", nbr)

	defer func() {
		bar.DeferMain()
	}()

	var fct = func(pgb semtps.SemBar, pkg audids.ID, fs string, afs *ast.File, abc ast.Decl) {
		// Registered first because defers execute in LIFO order: pgb.DeferWorker()
		// runs during panic unwinding, then this defer recovers and logs the panic.
		defer func() {
			if r := recover(); r != nil {
				o.u.ErrorStack(fmt.Sprintf("[Step 4] Recovered panic while updating declaration in file '%s' (declaration skipped): %v", fs, r), fmt.Errorf("panic: %v", r))
			}
		}()

		defer pgb.DeferWorker()

		switch i := abc.(type) {
		case *ast.FuncDecl:
			o.u.Info("[Step 4] Calling ProcessNode for FuncDecl in file '%s' ", fs)
			o.processNode(pgb, pkg, fs, afs, i, true)
		case *ast.GenDecl:
			o.u.Info("[Step 4] Calling ProcessNode for GenDecl in file '%s' ", fs)
			o.processNode(pgb, pkg, fs, afs, i, true)
		}
	}

	for filePath, ach := range lst {
		if o.u.Err() != nil {
			return o.u.Err()
		}

		o.u.Info("[Step 4] Calling AST Cache for file '%s' ", filePath)

		for _, adc := range ach.a.Decls {
			if err := bar.NewWorker(); err != nil {
				o.u.ErrorStack("[Step 4] Error updating file "+filePath, err)
				return err
			}

			go fct(bar, ach.p, filePath, ach.a, adc)
		}
	}

	if err := bar.WaitAll(); err != nil {
		o.u.ErrorStack("[Step 4] Error on waiting all threads", err)
	}

	for !bar.Completed() {
		bar.Inc(1)
		time.Sleep(time.Millisecond)
	}

	o.u.Info("[Step 4] Successfully completed global dependency resolution on %d files", len(lst))
	return nil
}

// parsePackage parses all source files in a module, either local or vendor.
// When isVendor is true it walks the vendor packages; otherwise it walks the
// local packages. It loads packages via x/tools/go/packages, registers each
// package in the AST manager, and then processes every file concurrently.
//
// The function uses x/tools/go/packages with a comprehensive mode that
// includes syntax, types, and module information. It processes files
// concurrently using a semaphore-based worker pool to limit resource
// consumption. Progress is reported via a progress bar.
//
// For vendor packages, the function constructs package patterns from the
// vendor dependency list discovered in Step1. For local packages, it uses
// the ./... pattern to match all packages under the module root.
//
// Module attribution for each package is resolved using findModDriver
// (exact attribution from go/packages) with findMod as a fallback for
// stdlib packages that have no module.
//
// Parameters:
//   - _ context.Context: the context for cancellation checks. This parameter is
//     currently unused in the function body; cancellation is delegated to the
//     progress bar (SemBar) which checks the context before creating new workers.
//   - isVendor bool: when true the function walks vendor packages under the
//     module's vendor directory; when false it walks local (non-vendor) packages
//     under the module root. This flag determines which package patterns are
//     constructed and whether the vendoring constraint is enforced during file
//     processing.
//
// Returns:
//   - error: nil on success; an error if the module was not initialized (Step1
//     was not called), if x/tools/go/packages fails to load packages, or if
//     errors occurred during concurrent file processing. If no vendor packages
//     are found when isVendor is true and no vendor dependencies were discovered
//     in Step1, returns nil without error.
func (o *mdl) parsePackage(_ context.Context, isVendor bool) error {
	var (
		od = o.getDirWork()

		err error

		alp []*astgop.Package
		alk *astgop.Package
		bar semtps.SemBar
		btl string
		mpk int
		mod audmod.Module

		nok = new(atomic.Bool)
		ptn = []string{"./..."}
		vdr = "packages"
		cfg = &astgop.Config{
			// TODO: fix go.work alignment problem
			// TODO: fix go generated code alignment
			Mode:       astgop.NeedName | astgop.NeedFiles | astgop.NeedSyntax | astgop.NeedTypes | astgop.NeedTypesInfo | astgop.NeedDeps | astgop.NeedImports | astgop.NeedModule,
			Context:    o.u,
			Logf:       o.u.Info,
			Dir:        od,
			Env:        nil,
			BuildFlags: flgFlags,
			Fset:       nil,
			ParseFile:  nil,
			Tests:      false,
			Overlay:    nil,
		}
	)

	defer func() {
		if bar != nil {
			bar.DeferMain()
		}
	}()

	// Retrieve the parsed module information for validation and access
	if mod = o.getMod(); mod == nil || mod.GetID() == 0 {
		return errors.New("module not initialized, call Step1 before other Step")
	}

	if isVendor && len(o.l) < 2 {
		// skip no vendor folder
		return nil
	}

	if isVendor {
		vdr = "vendor packages"
		btl = "Module " + mod.GetMod() + " (vendor)"
		ptn = make([]string, 0, len(ptn))

		for _, l := range o.l[1:] {
			p := filepath.Join("vendor", l)
			if _, e := os.Stat(filepath.Join(od, p)); e == nil {
				ptn = append(ptn, "."+string(filepath.Separator)+filepath.Join(p, "..."))
			}
		}

		if len(ptn) < 1 {
			// skip no vendor folder
			return nil
		}
	} else {
		btl = "Module " + mod.GetMod()
	}

	// Load all packages in the specified directory with required configurations for AST analysis
	if alp, err = astgop.Load(cfg, ptn...); err != nil {
		o.u.ErrorStack(fmt.Sprintf("[parsePackage][Path: %s] Cannot start AST for Golang", od), err)
		return err
	}

	// Validate that packages were successfully loaded to prevent empty processing
	if len(alp) < 1 {
		if !isVendor {
			err = errors.New("no " + vdr + " not found in path " + cfg.Dir)
			o.u.ErrorStack(fmt.Sprintf("[parsePackage][Path: %s] error trigger while parsing %s in module", od, vdr), err)
			return err
		}

		o.u.Info("[parsePackage][Path: %s] No AST %s found", od, vdr)
		return nil
	}

	// Count all syntax files across all packages for progress tracking and UI updates
	for i := 0; i < len(alp); i++ {
		if len(alp[i].Syntax) < 1 {
			continue
		}

		mpk += len(alp[i].Syntax)
	}

	// Initialize the progress bar with package count for visual feedback during processing
	bar = o.u.NewBar(btl, mpk)
	o.u.Info("[parsePackage][Path: %s] Found %d Entries for %d %s", od, mpk, len(alp), vdr)

	// Create package references quickly for all loaded packages to ensure proper tracking and management
	for _, alk = range alp {
		if len(alk.Syntax) < 1 {
			continue
		}

		var (
			fnd bool
			mpt string    // module path
			mid audids.ID // module id
			pkg audpkg.Package
			pth = cleanPkgPath(alk.PkgPath) // package path
		)

		o.u.Info("[parsePackage][Path: %s] Search package for %s", od, pth)

		// 1) Exact attribution by the driver (astgop.NeedModule): alk.Module.Path
		// eliminates the prefix-matching error class of findMod (e.g.,
		// github.com/a/bc can no longer incorrectly match the module github.com/a/b)
		fnd, mid, mpt = o.findModDriver(alk)

		switch {
		case fnd && mid > 0:
			o.u.Info("[parsePackage][Path: %s] Driver module '%s' (id: %d) for package %s", od, mpt, mid, pth)

		case fnd:
			// The driver knows the module but Step1 did not register it:
			// do not fall back to findMod (would reintroduce the wrong
			// prefix attribution); Step1 remains the sole registration
			// point → skip with warning
			o.u.Warning("[parsePackage][Path: %s] Driver module '%s' not registered by Step1 for package %s: skipped", od, mpt, pth)
			continue

		default:
			// No driver attribution (stdlib at top-level): fallback to findMod
			if mid, pth = o.findMod(pth); mid < 1 {
				o.u.Warning("[parsePackage][Path: %s] Module not found for package %s: skipped", od, pth)
				continue
			}
		}

		o.u.Info("[parsePackage][Path: %s] Adding package '%s' for module id %d", od, pth, mid)

		if pkg = o.a.PkgNewOrMerge(mid, pth); pkg != nil {
			pkg.SetStatusParsed()
			pkg.SetStatusVendor()
			pkg.UnSetStatusOutdated()

			o.a.PkgAdd(pkg)
			o.u.Info("[parsePackage][Path: %s] Package '%s' (id: %d) updated for module '%s' (id: %d), vendor: %v", od, pkg.GetFullPath(), pkg.GetID(), pkg.GetMod().GetMod(), pkg.GetModId(), pkg.IsVendor())
		}
	}

	// Process each package to analyze their files and declarations
	for _, alk = range alp {
		if len(alk.Syntax) < 1 {
			continue
		}

		var (
			pth string
			pid audids.ID
			pkg audpkg.Package
		)

		_, pid, pth = o.findPkg(alk.PkgPath)

		if pid < 1 {
			o.u.ErrorStack(fmt.Sprintf("[parsePackage][Path: %s] Error on find %s path %s with name %s", od, vdr, alk.PkgPath, alk.Name), errors.New("package not found for path "+pth))
			bar.Inc(len(alk.Syntax)) // increase the counter to prevent incomplete bar total
			continue
		}

		if pkg = o.a.PkgGet(pid); pkg == nil || pkg.IsEmpty() {
			o.u.ErrorStack(fmt.Sprintf("[parsePackage][Path: %s] Error on find %s path %s with name %s", od, vdr, alk.PkgPath, alk.Name), errors.New("package not found for path "+pth))
			bar.Inc(len(alk.Syntax)) // increase the counter to prevent incomplete bar total
			continue
		}

		if pkg.IsVendor() != isVendor {
			o.u.Info("[parsePackage][Path: %s] skip %s path %s with name %s, not respected vendoring constraint", od, vdr, alk.PkgPath, alk.Name)
			bar.Inc(len(alk.Syntax)) // increase the counter to prevent incomplete bar total
			continue
		}

		if len(alk.GoFiles) != len(alk.Syntax) {
			o.u.Error("[parsePackage][Path: %s] Syntax/GoFiles misaligned, file skipped", od)
			bar.Inc(len(alk.Syntax)) // increase the counter to prevent incomplete bar total
			continue
		}

		// Process each file within the package for detailed AST analysis
		for j, f := range alk.Syntax {
			if bar.Err() != nil {
				return nil // use deferMain to stop goroutines
			}

			// Create a new worker for concurrent processing
			if err = bar.NewWorker(); err != nil {
				o.u.ErrorStack(fmt.Sprintf("[parsePackage][Path: %s] error while create new worker", od), err)
				return err // use deferMain to stop goroutines
			}

			// Real file path extraction for logging and error reporting
			fn := alk.GoFiles[j]

			// add into cache (all passes, vendor files included)
			o.addAST(fn, pkg.GetID(), f, alk)

			// Launch concurrent processing of the file using goroutines for parallel execution
			fct := func(x context.Context, i audids.ID, n string, a *ast.File) {
				defer bar.DeferWorker()

				o.u.Info("[parsePackage][File %s] Parsing file", fn)
				if e := o.parseFile(x, i, n, a); e != nil {
					o.u.ErrorStack(fmt.Sprintf("[parsePackage][Path: %s] error while parsing file %s", od, n), e)
					nok.Store(true)
					return
				}
			}

			go fct(bar, pkg.GetID(), fn, f)
		}
	}

	// Wait for all concurrent processing to complete before proceeding
	if err = bar.WaitAll(); err != nil {
		o.u.ErrorStack(fmt.Sprintf("[parsePackage][Path: %s] error while waiting worker", od), err)
		return err
	}

	// Force update the progress bar to ensure completion status is properly displayed
	for !bar.Completed() {
		bar.Inc(1)
		time.Sleep(time.Millisecond)
	}

	// Wait for UI updates to complete before returning control
	time.Sleep(500 * time.Millisecond)

	// Check if any errors occurred during processing and return appropriate error
	if nok.Load() {
		err = errors.New("error trigger on Parsing Module")
		o.u.ErrorStack(fmt.Sprintf("[parsePackage][Path: %s] error while parsing module", od), err)
		return err
	}

	return nil
}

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
	"go/ast"
	"maps"
	"path/filepath"

	audids "github.com/nabbar/auditor/pkg/data/id"
	audmod "github.com/nabbar/auditor/pkg/data/mod"
	astgop "golang.org/x/tools/go/packages"
)

// getFileName returns the filename of the go.mod file.
//
// It retrieves the filename from the internal state with thread-safe access
// via the read mutex. This provides a consistent accessor for the Go module
// filename associated with this AST parser instance.
//
// Returns:
//   - string: The name of the go.mod file.
func (o *mdl) getFileName() string {
	o.x.RLock()
	defer o.x.RUnlock()
	return o.f
}

// getDirWork returns the working directory path where the go.mod file is located.
//
// It retrieves the directory from the internal state with thread-safe access
// via the read mutex. This provides a consistent accessor for the module root
// directory associated with this AST parser instance.
//
// Returns:
//   - string: The directory path containing the go.mod file.
func (o *mdl) getDirWork() string {
	o.x.RLock()
	defer o.x.RUnlock()
	return o.d
}

// getFilePath returns the full path to the go.mod file.
//
// It constructs the complete file path by joining the working directory with
// the filename. Both component accessors are thread-safe, so the result is
// consistent with the current internal state.
//
// Returns:
//   - string: The absolute path to the go.mod file.
func (o *mdl) getFilePath() string {
	return filepath.Join(o.getDirWork(), o.getFileName())
}

// setMod stores a closure that retrieves module information by ID.
//
// It creates a function closure that captures the module ID and calls
// ModGet on the auditor instance, enabling lazy access to module data.
// Write access is protected by the write mutex to ensure consistency
// during concurrent AST parsing.
//
// Parameters:
//   - id: The module identifier used to look up the module in the auditor.
func (o *mdl) setMod(id audids.ID) {
	o.x.Lock()
	defer o.x.Unlock()

	o.m = func() audmod.Module {
		return o.a.ModGet(id)
	}
}

// getMod retrieves the current module information.
//
// It calls the stored closure returned by setMod to obtain the module
// object. If no closure has been set, it returns nil. Read access is
// protected by the read mutex to ensure thread-safe concurrent access.
//
// Returns:
//   - audmod.Module: The module object, or nil if setMod was not called.
func (o *mdl) getMod() audmod.Module {
	o.x.RLock()
	defer o.x.RUnlock()

	if o.m != nil {
		return o.m()
	}

	return nil
}

// addAST stores a parsed AST file in the per-module cache indexed by source path.
//
// It persists the AST File together with the package ID and the go/packages
// Package object so that subsequent lookups can retrieve the file without
// re-parsing. Write access is protected by the write mutex. The cache map is
// lazily initialized on the first insertion to avoid unnecessary allocation.
//
// Parameters:
//   - path: The source-file path used as the cache key.
//   - pkg:  The package identifier for the source file.
//   - afs:  The parsed AST File from go/parser.
//   - alk:  The go/packages Package object for type-checking support.
func (o *mdl) addAST(path string, pkg audids.ID, afs *ast.File, alk *astgop.Package) {
	o.x.Lock()
	defer o.x.Unlock()

	if o.s == nil {
		o.s = make(map[string]astCache)
	}

	o.s[path] = astCache{
		p: pkg,
		a: afs,
		k: alk, // go/packages Package for type-checking support
	}
}

// listAST returns a defensive copy of the entire AST cache.
//
// It creates a shallow copy of the cache map so that callers can iterate over
// all parsed source files without holding a lock on the module instance. The
// copy is made under a read lock to ensure a consistent snapshot.
//
// Returns:
//   - map[string]astCache: A new map with the same keys and astCache values
//     as the internal cache, keyed by source-file path.
func (o *mdl) listAST() map[string]astCache {
	o.x.RLock()
	defer o.x.RUnlock()

	var r = make(map[string]astCache)
	maps.Copy(r, o.s)

	return r
}

// findAST looks up a cached AST file by source path.
//
// It returns a pointer to a copy of the astCache entry for the given path, or
// nil if no entry exists. Mutating the pointed value does not affect the
// cache. The cache is protected by a read lock to ensure thread-safe
// concurrent access.
//
// Parameters:
//   - fs: The source-file path to look up in the cache.
//
// Returns:
//   - *astCache: A pointer to the cached AST entry, or nil if not found.
func (o *mdl) findAST(fs string) *astCache {
	o.x.RLock()
	defer o.x.RUnlock()

	if o.s == nil {
		return nil
	}

	if v, ok := o.s[fs]; ok {
		return &v
	}

	return nil
}

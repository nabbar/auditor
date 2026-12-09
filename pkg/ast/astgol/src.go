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
	"go/ast"
	"os"
	"path/filepath"
)

// getFileSrc reads the source code of a file from disk.
//
// It provides secure file access by using os.OpenRoot to restrict reads to a
// specific directory, preventing path-traversal attacks. If the path is relative,
// it is resolved to an absolute path first. File existence is validated before
// reading. The Root is closed via deferred cleanup to prevent resource leaks.
//
// Parameters:
//   - path: The file path, which may be absolute or relative.
//
// Returns:
//   - []byte: The raw file content suitable for AST parsing.
//   - error: Any error encountered, including file-not-found or permission errors.
func (o *mdl) getFileSrc(path string) ([]byte, error) {
	var (
		e error
		r *os.Root
	)

	defer func() {
		if r != nil {
			_ = r.Close()
		}
	}()

	// Convert relative path to absolute path for consistent handling
	if !filepath.IsAbs(path) {
		path, _ = filepath.Abs(path)
	}

	// Validate that the file exists before attempting to read it
	if _, e = os.Stat(path); e != nil {
		return nil, e
	}

	// Open the directory containing the file for secure access
	if r, e = os.OpenRoot(filepath.Dir(path)); e != nil {
		return nil, e
	}

	// Read the specific file from the opened directory
	return r.ReadFile(filepath.Base(path))
}

// getSrc retrieves the source code bytes for a specific AST node.
//
// It calculates the byte range of the node using getPosition, then checks the
// content cache before reading from disk. If the cache miss occurs, the file is
// read via getFileSrc and stored in the cache for future lookups. Context
// cancellation is checked before cache writes to avoid storing content on
// interrupted operations.
//
// Parameters:
//   - ctx: Context for cancellation and timeout management.
//   - path: The source-file path containing the AST node.
//   - afs: The AST File providing file-level position context.
//   - adc: The AST Node whose source bytes are requested.
//
// Returns:
//   - []byte: The exact byte range of the node within the file.
//   - error: Any error from position calculation, cache lookup, or file I/O.
func (o *mdl) getSrc(ctx context.Context, path string, afs *ast.File, adc ast.Node) ([]byte, error) {
	var (
		err error
		cnt []byte
		stt int
		ste int
	)

	// Calculate the start and end positions for the AST node within the file
	stt, ste = o.getPosition(afs, adc)
	if stt <= 0 || ste <= 0 {
		return nil, errors.New("cannot retrieve content of file " + path)
	} else if stt > ste {
		return nil, errors.New("invalid position in file " + path)
	}

	// Attempt to retrieve cached file content first to avoid redundant disk I/O
	if cnt, err = o.getCacheFile(ctx, path); err != nil {
		return nil, err
	}

	// Validate that the cached content is sufficient for the requested range
	if len(cnt) > 0 && len(cnt) < ste {
		return nil, errors.New("out of range for file " + path)
	}

	// Return cached content if available and within bounds
	if len(cnt) > 0 {
		return cnt[stt:ste], nil
	}

	// Read the file from disk if not cached
	if cnt, err = o.getFileSrc(path); err != nil {
		return nil, err
	}

	o.x.Lock()
	defer o.x.Unlock()

	// Check for context cancellation before proceeding with cache update
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	// Initialize the cache map if it's empty
	if len(o.c) < 1 {
		o.c = make(map[string][]byte)
	}

	// Store the file content in the cache for future access
	o.c[path] = cnt

	// Validate that the retrieved content is sufficient for the requested range
	if len(cnt) < ste {
		return nil, errors.New("out of range for file " + path)
	}

	// Return the extracted byte range from the file content
	return cnt[stt:ste], nil
}

// getCacheFile retrieves cached file content for a given path.
//
// It looks up the path in the content cache under a read lock. If the context
// has been cancelled, it returns the error immediately. If no cached content
// exists for the path, it returns nil, nil.
//
// Parameters:
//   - ctx: Context for cancellation management.
//   - pth: The file path to look up in the cache.
//
// Returns:
//   - []byte: Cached content, or nil if not present.
//   - error: Context cancellation error, or nil.
func (o *mdl) getCacheFile(ctx context.Context, pth string) ([]byte, error) {
	o.x.RLock()
	defer o.x.RUnlock()

	// Check for context cancellation before accessing cached data
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	// Retrieve cached content if it exists for the specified path
	if cnt, fnd := o.c[pth]; fnd {
		return cnt, nil
	}

	return nil, nil
}

// getPosition calculates the byte offsets of an AST node within its file.
//
// It returns the start and end byte positions relative to the file's beginning
// (afs.FileStart). For *ast.FuncDecl and *ast.GenDecl nodes, if a documentation
// comment block exists and extends beyond the node's own range, the positions
// are adjusted to include the comment. This ensures that source extraction for
// these nodes captures the full declaration including its documentation.
//
// Parameters:
//   - afs: The AST File providing the file start offset.
//   - adc: The AST Node whose byte range is requested.
//
// Returns:
//   - int: Start byte offset relative to the file beginning.
//   - int: End byte offset relative to the file beginning.
func (o *mdl) getPosition(afs *ast.File, adc ast.Node) (int, int) {
	// Validate that both AST nodes are not nil
	if afs == nil || adc == nil {
		return -1, -1
	}

	var (
		pst = adc.Pos()
		pse = adc.End()
	)

	// Handle function declaration nodes to include documentation comments in positioning
	if add, ok := adc.(*ast.FuncDecl); ok {
		if add.Doc != nil {
			// Adjust start position if documentation exists and starts before the function
			if add.Doc.Pos() < adc.Pos() {
				pst = add.Doc.Pos()
			}
			// Adjust end position if documentation exists and ends after the function
			if add.Doc.End() > adc.End() {
				pse = add.Doc.End()
			}
		}
	}

	// Handle general declaration nodes to include documentation comments in positioning
	if add, ok := adc.(*ast.GenDecl); ok {
		if add.Doc != nil {
			// Adjust start position if documentation exists and starts before the declaration
			if add.Doc.Pos() < adc.Pos() {
				pst = add.Doc.Pos()
			}
			// Adjust end position if documentation exists and ends after the declaration
			if add.Doc.End() > adc.End() {
				pse = add.Doc.End()
			}
		}
	}

	// Return byte offsets relative to the file's starting position for precise extraction
	return int(pst) - int(afs.FileStart), int(pse) - int(afs.FileStart)
}

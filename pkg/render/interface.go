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

// Package render provides functionality for rendering audit entries into structured formats,
// including extracting headers from markdown content and processing templates.
//
// This package enables the transformation of audit data into various output formats by utilizing
// Go's text/template engine. It supports header extraction from markdown-style content and
// provides a flexible interface for custom rendering logic.
package render

import (
	"bytes"
	"errors"
	"strings"
	"text/template"

	audent "github.com/nabbar/auditor/pkg/data/entry"
)

var (
	ErrTplEmpty = errors.New("template is empty")
)

// Header represents a structured header entry extracted from markdown content.
// It includes the title, normalized anchor identifier, and heading level.
type Header struct {
	Title  string
	Anchor string
	Level  int
}

// Render defines the interface for rendering audit entries into formatted output.
// The interface supports parsing audit data with templates and extracting headers from text content.
type Render interface {
	// Parse renders an audit entry using a pre-compiled template.
	// It returns the rendered string output or an error if rendering fails.
	Parse(ent audent.Entry) ([]byte, error)

	// Head extracts all markdown-style headers from a given string content.
	// It returns a slice of Header structs representing the extracted headers.
	Head(str string) []Header
}

// New initializes and returns a new Render instance based on the provided template string.
//
// Parameters:
//   - tpl: A string containing the Go template used for rendering audit entries.
//
// Returns:
//   - A Render interface implementation.
//   - An error if the template is invalid or empty.
//
// The function validates the template string, compiles it using Go's text/template engine,
// and returns a structured renderer that can be used to process audit entries.
func New(tpl []byte, cmp [][]byte) (Render, error) {
	var (
		err error
		eng = template.New("auditor").Funcs(template.FuncMap{
			"codeQuote": func() string { return "`" },
			"toLower":   strings.ToLower,
			"toUpper":   strings.ToUpper,
			"dict": func(values ...any) (map[string]any, error) {
				if len(values)%2 != 0 {
					return nil, errors.New("dict expects an even number of arguments")
				}

				d := make(map[string]any, len(values)/2)

				for i := 0; i < len(values); i += 2 {
					if key, ok := values[i].(string); ok {
						d[key] = values[i+1]
					}
				}

				return d, nil
			},
			"add": func(a, b int) int {
				return a + b
			},
			"indent": func(level int) string {
				return strings.Repeat("    ", level)
			},
		})
	)

	if tpl = bytes.TrimSpace(tpl); len(tpl) < 10 {
		return nil, ErrTplEmpty
	}

	// Initialize the abstract compiler matrix and append structural function mappings.
	// This step compiles the template into a usable structure for rendering.
	if eng, err = eng.Parse(string(tpl)); err != nil {
		return nil, err
	}

	for _, b := range cmp {
		if eng, err = eng.Parse(string(b)); err != nil {
			return nil, err
		}
	}

	return &mod{
		tpl: eng,
	}, nil
}

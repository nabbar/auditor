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

// fixtureCollisionWB is the E2 alias-collision trap: the first import is not
// aliased and its path segment ("al") equals the alias of the second import,
// so the AST fallback loop (guessPkgName) would steal "go.example.com/x/al"
// if the exact resolution via TypesInfo.Uses did not win.
const fixtureCollisionWB = `package main

import (
	"go.example.com/x/al"
	al "go.example.com/x/y"
)

var _ other.A

func h(v al.T) {}
`

// fixtureCollisionAlWB is the package at go.example.com/x/al whose real
// package name ("other") differs from its path segment ("al"): naming the
// package "al" would be a redeclaration at compile time; it is the path
// segment that traps guessPkgName.
const fixtureCollisionAlWB = `package other

type A int
`

const fixtureMainWB = `package main

import (
	"go/ast"

	"go.example.com/x/y"
)

type S struct{ A int }

type MyInt int

type I interface{ M() }

type Handler func(y.T) S

func (s S) M() {}

// DocC documents the const block.
const (
	C int = 1
	D    = 2
)

var V y.T

func f(a y.T, b ast.File) {}

func g[T any](v T) {}

func Exported() {}

func main() {
	s := S{}
	s.M()
	y.Println()
	f(y.T{}, ast.File{})
}
`

// fixtureAliasWB uses an aliased import, resolved canonically by
// resolveImportPath via TypesInfo.Uses.
const fixtureAliasWB = `package main

import dbt "go.example.com/x/y"

var W dbt.T
`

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

package astgol_test

// fixtureRegression is a Go source file exercising the B1/B2 regression
// cases: a function with grouped multi-name params and multiple outputs.
const fixtureRegression = `package main

import "go/ast"

// calc has grouped params (a, b int) and two outputs (int, error):
// B1 verifies outputs land in Outputs (not Inputs), B2 verifies the
// param order is deterministic (a at 0, b at 1).
func calc(a, b int) (int, error) { return a + b, nil }

func withFile(f ast.File) {}

func main() {}
`

// fixtureMain is the main package of the test fixture: it uses a stdlib
// import (go/ast), an aliased external import (dbt), a struct, grouped
// consts with inheritance, a var, a generic function and a plain function.
const fixtureMain = `package main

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

// fixtureAlias exercises an aliased import (resolved canonically by
// resolveImportPath via TypesInfo.Uses).
const fixtureAlias = `package main

import dbt "go.example.com/x/y"

var W dbt.T
`

// fixtureRegressionBad exercises the error path of the upd* loops (B25/R23):
// the second param of withBad is a parenthesized selector on an absent
// package, which parseExprCode cannot classify (default case, ok=false), so
// getParams fails on it and updFunc must place a nil placeholder at position 1.
// The selector is deliberately NOT imported: an unresolvable import would
// make go list fail the whole load; an undefined identifier only produces a
// type error, which go list -e tolerates.
const fixtureRegressionBad = `package main

// withBad has a second param whose type cannot be classified: getParams
// fails on it and the upd* loop must keep the position (nil placeholder),
// not compact the following params.
func withBad(a int, b (missing.Type)) {}

func main() {}
`

// fixtureConvB40 is the B40 original bug case: the ValueSpec of v has no
// explicit type and its value is a conversion whose Fun is a ParenExpr
// (*int), a node absent from the parseExprCode switch. Only the type checker
// (TypesInfo.TypeOf) can resolve the value expression to its exact type.
const fixtureConvB40 = `package main

import "unsafe"

var i int = 42

var v = *(*int)(unsafe.Pointer(&i))
`

// fixturePlainB40 is the UC3 non-regression fixture: plain variables resolved
// through the normal syntactic path (explicit type, literal, block position).
const fixturePlainB40 = `package main

var w int = 7
var x = "s"

var (
	y1 = 1
	y2 int
)
`

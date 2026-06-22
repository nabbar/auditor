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

package engine

import (
	audpkg "github.com/nabbar/auditor/pkg/data/pkg"
	librun "github.com/nabbar/golib/runner"
	semtps "github.com/nabbar/golib/semaphore/types"
)

func (o *eng) Review(pth string) error {
	defer func() {
		if r := recover(); r != nil {
			librun.RecoveryCaller("auditor/engine/Review", r)
		}
	}()

	if e := o.ReviewEntries(); e != nil {
		return e
	}

	if e := o.ReviewPackage(); e != nil {
		return e
	}

	if e := o.ReviewModule(); e != nil {
		return e
	}

	return nil
}

func (o *eng) ReviewEntries() error {
	defer func() {
		if r := recover(); r != nil {
			librun.RecoveryCaller("auditor/engine/ReviewEntries", r)
		}
	}()

	var bar semtps.SemBar

	defer func() {
		if bar != nil {
			bar.DeferMain()
		}
	}()

	o.u.Info("Review entries")
	bar = o.u.NewBar("Review entries", len(o.i))

	for i := 0; i < len(o.i); i++ {
		if err := bar.NewWorker(); err != nil {
			o.u.ErrorStack("cannot create new worker for analyze entries", err)
			return err
		}

		go func(n uint64) {
			defer bar.DeferWorker()

			ent := o.d.EntGet(o.i[n])

			if ent == nil || ent.IsEmpty() {
				// skip not valid entry
				return
			}

			if ent.GetID() == 0 {
				// skip not valid entry
				return
			}

			if ent.IsVendor() {
				// skip vendor entry
				return
			}

			// render prompt for language and type
			// call LLM for report
			// register report

		}(uint64(i))
	}

	if err := bar.WaitAll(); err != nil {
		o.u.ErrorStack("cannot wait all worker for analyze entries", err)
		return err
	}

	// force update bar
	o.u.FinishBar(bar)

	return nil
}

func (o *eng) ReviewPackage() error {
	defer func() {
		if r := recover(); r != nil {
			librun.RecoveryCaller("auditor/engine/ReviewPackage", r)
		}
	}()

	var bar semtps.SemBar

	defer func() {
		if bar != nil {
			bar.DeferMain()
		}
	}()

	o.u.Info("Review packages")
	bar = o.u.NewBar("Review packages", o.d.PkgLen())

	o.d.PkgWalk(func(pkg audpkg.Package) bool {
		defer bar.Inc(1)

		if pkg == nil || pkg.IsEmpty() {
			// skip not valid entry
			return true
		}

		if pkg.GetID() == 0 {
			// skip not valid entry
			return true
		}

		if pkg.IsVendor() {
			// skip vendor entry
			return true
		}

		// collect report of all entries of the package
		// render prompt for package
		// call LLM for report
		// register report

		return true
	})

	// force update bar
	o.u.FinishBar(bar)

	return nil
}

func (o *eng) ReviewModule() error {
	defer func() {
		if r := recover(); r != nil {
			librun.RecoveryCaller("auditor/engine/ReviewModule", r)
		}
	}()

	var bar semtps.SemBar

	defer func() {
		if bar != nil {
			bar.DeferMain()
		}
	}()

	o.u.Info("Review modules")
	bar = o.u.NewBar("Review modules", o.d.PkgLen())

	o.d.PkgWalk(func(pkg audpkg.Package) bool {
		defer bar.Inc(1)

		if pkg == nil || pkg.IsEmpty() {
			// skip not valid entry
			return true
		}

		if pkg.GetID() == 0 {
			// skip not valid entry
			return true
		}

		if pkg.IsVendor() {
			// skip vendor entry
			return true
		}

		// collect report of all packages of the module
		// render prompt for module
		// call LLM for module
		// register module

		return true
	})

	// force update bar
	o.u.FinishBar(bar)

	return nil
}

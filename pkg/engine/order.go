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
	audent "github.com/nabbar/auditor/pkg/data/entry"
	audids "github.com/nabbar/auditor/pkg/data/id"
	librun "github.com/nabbar/golib/runner"
	semtps "github.com/nabbar/golib/semaphore/types"
)

func (o *eng) ReOrder() error {
	defer func() {
		if r := recover(); r != nil {
			librun.RecoveryCaller("auditor/engine/ReOrder", r)
		}
	}()

	var (
		bar semtps.SemBar
		cnt uint64

		done = make(map[audids.ID]struct{})
	)

	defer func() {
		if bar != nil {
			bar.DeferMain()
		}
	}()

	o.u.Info("Reorder entries")
	bar = o.u.NewBar("Reorder entries", o.d.EntLen())

	o.i = make(map[uint64]audids.ID)

	o.d.EntWalk(func(ent audent.Entry) bool {
		defer bar.Inc(1)

		if ent == nil || ent.IsEmpty() || ent.IsVendor() {
			return true
		}

		if _, k := done[ent.GetID()]; k {
			// still added
			return true
		}

		for _, dp := range ent.GetDependTreeUI(o.u) {
			id := dp.GetID()

			if _, k := done[id]; !k {
				done[id] = struct{}{}
				o.u.Info("[ReOrder][Entry %s (id %d)] Add entry to position %d", dp.GetFullPath(), id, cnt)
				o.i[cnt] = id
				cnt++
			}
		}

		if _, k := done[ent.GetID()]; !k {
			id := ent.GetID()
			done[id] = struct{}{}

			o.u.Info("[ReOrder][Entry %s (id %d)] Add entry to position %d", ent.GetFullPath(), id, cnt)

			o.i[cnt] = id
			cnt++
		}

		return true
	})

	o.u.FinishBar(bar)

	return nil
}

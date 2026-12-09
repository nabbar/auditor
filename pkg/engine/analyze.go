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
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	audids "github.com/nabbar/auditor/pkg/data/id"
	libdur "github.com/nabbar/golib/duration"
	librun "github.com/nabbar/golib/runner"
	semtps "github.com/nabbar/golib/semaphore/types"
)

func (o *eng) Analyze(pth string) error {
	defer func() {
		if r := recover(); r != nil {
			librun.RecoveryCaller("auditor/engine/Analyze", r)
		}
	}()

	var (
		err error
		ort *os.Root
		ids []audids.ID
		cnt int64
		nbr int

		gbl semtps.SemBar
		wbl semtps.SemBar

		rdy map[audids.ID]struct{}
	)

	defer func() {
		if ort != nil {
			_ = ort.Close()
		}
	}()

	if len(pth) > 0 {
		if ort, err = os.OpenRoot(pth); err != nil {
			o.u.ErrorStack("[Engine][Analyze] cannot use prompt/response path", err)
			return err
		}
	}

	ids = slices.Collect(maps.Values(o.i))
	gbl = o.u.NewBar("Analyze entries", len(o.i))
	defer gbl.DeferMain()

	for {
		nbr++

		if wbl != nil {
			wbl.DeferMain()
		}

		rdy, cnt = o.analyzeReady(ids)

		if len(rdy) < 1 {
			return nil
		}

		wbl = o.u.NewDropBar(fmt.Sprintf("Analyze wave #%d - %d entries", nbr, len(rdy)), len(rdy))

		if gbl.Current() != cnt {
			gbl.Reset(int64(len(o.i)), cnt)
		}

		for id := range rdy {
			if e := wbl.NewWorker(); e != nil {
				o.u.ErrorStack("[Engine][Analyze] cannot create worker", e)
				return e
			}

			go func(id audids.ID) {
				defer func() {
					if r := recover(); r != nil {
						librun.RecoveryCaller("auditor/engine/Analyze/worker", r)
					}
				}()

				defer wbl.DeferWorker()
				defer func() {
					if gbl.Err() == nil && !gbl.Completed() {
						gbl.Inc(1)
					}
				}()

				_ = o.analyzeEntry(wbl, ort, id)
			}(id)
		}

		if e := wbl.WaitAll(); e != nil {
			o.u.ErrorStack("[Engine][Analyze] cannot wait all worker", e)
			return e
		}
	}
}

func (o *eng) analyzeEntry(ctx context.Context, ort *os.Root, id audids.ID) error {
	var (
		ent = o.d.EntGet(id)
		f   *os.File
		e   error
		att int
	)

	if ent == nil || ent.IsEmpty() || ent.IsStatusAnalyzed() {
		return nil
	}

	if ort != nil {
		var (
			er error
			p  = strings.Join(strings.Split(ent.GetFullPath(), string(filepath.Separator)), "-")
		)

		if f, er = ort.Create(fmt.Sprintf("%s-%d.txt", p, id)); er != nil {
			o.u.ErrorStack("cannot create prompt/response file "+ent.GetFullPath()+".txt", er)
			return er
		}

		defer func() {
			_ = f.Close()
		}()
	}

	for {
		if f != nil {
			_ = f.Truncate(0)
			_ = f.Sync()
		}

		if e = o.l.Analyze(ctx, id, f); e != nil {
			att++
			o.u.ErrorStack(fmt.Sprintf("error on analyze entry id %d (attempt %d), retrying...", id, att), e)

			select {
			case <-time.After(libdur.Seconds(int64(5 << min(att, 6))).Time()):
				// do again
			case <-ctx.Done():
				return ctx.Err()
			}

			continue
		}

		att = 0

		// le LLM met à jour entrée/sortie, résumés... et pose le statut:
		// c'est lui qui décide si l'entrée est analysée ou doit refaire un tour
		if ent = o.d.EntGet(id); ent != nil && ent.IsStatusAnalyzed() {
			return nil
		}
	}
}

func (o *eng) analyzeReady(ids []audids.ID) (map[audids.ID]struct{}, int64) {
	var (
		rdy = make(map[audids.ID]struct{}, len(ids))
		dne int64
	)

	for _, id := range ids {
		ent := o.d.EntGet(id)

		if ent == nil || ent.IsEmpty() || ent.IsStatusAnalyzed() {
			// invalide, ou déjà analysé lors d'une exécution précédente (reprise)
			dne++
			continue
		}

		n := 0

		for _, d := range ent.GetDepend() {
			if d == nil || d.IsEmpty() || d.GetID() == id {
				continue
			}

			if !d.IsStatusAnalyzed() {
				n++
			}
		}

		if n < 1 {
			rdy[id] = struct{}{}
		}
	}

	return rdy, dne
}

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

package reports_test

import (
	"encoding/json"
	"testing"

	"github.com/fxamacker/cbor/v2"
	audrep "github.com/nabbar/auditor/pkg/data/reports"
	audsts "github.com/nabbar/auditor/pkg/data/status"
)

// TestReportFields verifies the Report struct fields and that status bits are preserved.
func TestReportFields(t *testing.T) {
	r := audrep.Report{
		Name:    "ReportSecurity",
		Content: "# Security report\nnothing to signal",
		Status:  audsts.Parsed | audsts.Analyzed,
	}

	checkEqual(t, r.Name, "ReportSecurity")
	checkTrue(t, r.Status.IsParsed() && r.Status.IsAnalyzed(), "status bits must be preserved")
}

// TestReportJSONRoundTrip verifies that a report survives a JSON marshal/unmarshal round trip.
func TestReportJSONRoundTrip(t *testing.T) {
	r := audrep.Report{
		Name:    "ReportPerf",
		Content: "slow call in f()",
		Status:  audsts.Audited1,
	}

	p, err := json.Marshal(r)
	checkNoErr(t, err)

	var got audrep.Report
	checkNoErr(t, json.Unmarshal(p, &got))

	checkEqual(t, got.Name, r.Name)
	checkEqual(t, got.Content, r.Content)
	checkEqual(t, got.Status, r.Status)
}

// TestReportCBORRoundTrip verifies that a report survives a CBOR marshal/unmarshal round trip.
func TestReportCBORRoundTrip(t *testing.T) {
	r := audrep.Report{Name: "R", Content: "c", Status: audsts.Outdated}

	p, err := cbor.Marshal(r)
	checkNoErr(t, err)

	var got audrep.Report
	checkNoErr(t, cbor.Unmarshal(p, &got))

	checkEqual(t, got.Name, r.Name)
	checkEqual(t, got.Content, r.Content)
	checkEqual(t, got.Status, r.Status)
}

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

package reports

import (
	audsts "github.com/nabbar/auditor/pkg/data/status"
)

// Report is the data structure that holds a single audit report.
//
// A Report carries the output of one diagnostic analysis. It is stored as a
// value in the map[string]reports.Report fields of the module, package, and
// entry data models, where the Name field is used as the map key.
//
// Fields:
//   - Name: the unique identifier of the report, used as the map key when
//     stored in a model's report map.
//   - Content: the human-readable text produced by the diagnostic analysis.
//   - Status: the bit-field that records which processing phases have been
//     completed for the element associated with this report.
type Report struct {
	// Name is the unique identifier of the report. It is used as the map key
	// when the report is stored in a model's report map
	// (map[string]reports.Report). The name should be descriptive enough to
	// distinguish reports from the same element, for example
	// "ReportSecurity" or "ReportPerformance".
	Name string

	// Content holds the human-readable text produced by a diagnostic analysis.
	// The type is a plain string; the format of the text (for example Markdown
	// or plain text) is determined by the component that generates the report
	// and is not enforced by this type.
	Content string

	// Status records which processing phases have been completed for the
	// element associated with this report. It is a bit-field where each bit
	// corresponds to one phase: Parsed, Vendor, Analyzed, Audited1 through
	// Audited4, and Outdated. Multiple phases can be active simultaneously.
	// See the status package for the complete list of phases and the methods
	// to inspect, set, and clear individual bits.
	Status audsts.Status
}

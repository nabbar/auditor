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

// Package show implements the "list" CLI command that enumerates all parsed
// source entries and vendor dependencies stored in the in-memory data manager.
// It provides a human-readable, structured output organized by Module, Package,
// and Entry hierarchy, with each construct's unique ID, full path, type,
// and status displayed. This command is primarily intended for diagnostic and
// inspection purposes, allowing auditors and developers to verify the state of
// the internal data collection before proceeding to semantic analysis or
// report generation stages.
package show

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	audpkg "github.com/nabbar/auditor/pkg"
	audent "github.com/nabbar/auditor/pkg/data/entry"
	audids "github.com/nabbar/auditor/pkg/data/id"
	audprm "github.com/nabbar/auditor/pkg/data/params"
	audtps "github.com/nabbar/auditor/pkg/data/types"
	spfcbr "github.com/spf13/cobra"
)

// CommandShowName holds the display name of the CLI command as registered
// with the Cobra framework. This identifier is used to invoke the command from
// the command line (e.g. "auditor list").
//
// CommandShowShort is the one-line summary displayed when users run
// "auditor --help". It gives a concise description of the "list" command's
// purpose.
//
// CommandShowLong is the extended description displayed when users run
// "auditor help list" or "auditor list --help". It explains the command's
// behavior, output format, and pre-flight validation requirements in detail.
//
// CommandShowUsage is the usage pattern string shown in the help output.
// An empty value means Cobra will auto-generate a standard usage line.
//
// CommandShowExample holds example invocation strings displayed in the
// help output. An empty value means no usage examples are provided.
const (
	CommandShowName  = "show"
	CommandShowShort = "Enumerate all parsed source entries and vendor dependencies stored in memory"
	CommandShowLong  = `
Enumerate all parsed source entries stored in the in-memory data manager.  

  The 'list' command is a diagnostic and inspection utility designed to output 
  the current state of the internal in-memory data collection. It provides a 
  clear, human-readable ledger of all structural code constructs (entries) 
  identified during the parsing phases (e.g., after running 'step1' and subsequent steps).

  The output categorizes and lists every successfully cataloged element, giving 
  auditors and developers immediate visibility into what the engine has mapped 
  before proceeding to complex semantic analysis or report generation.


Output Format
  The command iterates through the in-memory manager and displays the project 
  source entries structured hierarchically:
  
  - Module: The top-level project root container.
  - Package: The logical grouping of source files within a module.
  - Entry: Individual code constructs (e.g., functions, types, variables, constants).
  - Depend: Dependency references associated with each entry.

  Each listed element displays:
  - Internal ID: The unique identifier assigned by the in-memory collection.
  - Full Path / Name: The structural path or name of the source element.
  - Type & Status: The categorized code construct type and its current lifecycle status.

Pre-Flight Validation
  To execute successfully, the command requires a populated in-memory state. 
  It will verify that at least one Module, Package, and Entry exist before 
  attempting to iterate and display the contents.
`
	CommandShowUsage   = ""
	CommandShowExample = ""
)

var (
	flgID bool

	lstIds = make([]audids.ID, 0)
)

// InitCmd creates and configures the Cobra command for the "list" CLI
// sub-command. It instantiates a new command using the predefined constant
// values for name, short description, long description, usage pattern, and
// example text, all sourced from the package-level const block.
//
// The resulting command is configured with the following behavior:
//   - It accepts no positional arguments (cobra.NoArgs).
//   - Its PreRunE hook is bound to the preRun function, which performs
//     pre-flight validation of the in-memory data manager state before
//     allowing the command to execute.
//   - Its RunE hook is bound to the run function, which performs the
//     actual enumeration and output of stored entries and dependencies.
//
// The returned *spfcbr.Command should be attached to the root CLI application
// by the caller, so that the "auditor list" invocation becomes available.
func InitCmd() *spfcbr.Command {
	// Create the Cobra command with the constant-defined metadata.
	cmd := audpkg.GetCobra().NewCommand(CommandShowName, CommandShowShort, CommandShowLong, CommandShowUsage, CommandShowExample)
	// The command accepts no positional arguments since it operates on the
	// in-memory data store without requiring additional input from the user.
	cmd.Args = spfcbr.MinimumNArgs(1)
	// Bind the pre-flight validation hook that checks whether the in-memory
	// data manager contains at least one module, one package, and one entry.
	// If any of these conditions are not met, the command aborts with an
	// error before the run phase is reached.
	cmd.PreRunE = preRun
	// Bind the main execution hook that iterates over all stored modules,
	// packages, entries, and their dependencies, printing a structured
	// hierarchy to standard output.
	cmd.RunE = run

	cmd.PersistentFlags().BoolVarP(&flgID, "id", "", false, "specify if arguments are id instead of <module>/<path>/<entry name>")

	return cmd
}

// preRun performs pre-flight validation of the in-memory data manager before
// the command is allowed to execute. It verifies that the data store contains
// a minimum viable state by checking three conditions:
//   - At least one module exists (ModLen >= 1).
//   - At least one package exists (PkgLen >= 1).
//   - At least one entry exists (EntLen >= 1).
//
// If any of these checks fails, an error is returned with a descriptive
// message indicating which structural element is missing from the parsed
// data. Returning a non-nil error from PreRunE prevents the RunE hook
// from executing, effectively aborting the command before any output is
// generated. This is necessary because the run function expects a populated
// data store and would produce empty or misleading output otherwise.
func preRun(_ *spfcbr.Command, args []string) error {
	// Verify that at least one module was discovered during the scanning
	// phase. Without any modules, there is nothing to enumerate.
	if audpkg.GetDBManager().ModLen() < 1 {
		return fmt.Errorf("scanning files result no modules")
	}

	// Verify that at least one package was discovered. Packages are the
	// organizational units within modules, and their absence indicates
	// an incomplete or empty parse result.
	if audpkg.GetDBManager().PkgLen() < 1 {
		return fmt.Errorf("scanning files result no packages")
	}

	// Verify that at least one entry (code construct) was discovered.
	// Entries represent the individual source-level elements such as
	// functions, types, variables, constants, etc. Without entries there
	// is no substantive data to display.
	if audpkg.GetDBManager().EntLen() < 1 {
		return fmt.Errorf("scanning files result no entries")
	}

	if len(args) < 1 || len(args[0]) < 1 {
		return nil
	}

	for i := range args {
		if !flgID {
			lstIds = append(lstIds, audids.GenID(args[i]))
			continue
		}

		if v, e := strconv.ParseUint(args[i], 10, 64); e != nil {
			return e
		} else {
			lstIds = append(lstIds, audids.GetID(v))
		}
	}

	return nil
}

// run executes the primary enumeration logic of the "list" command. It
// iterates over the in-memory data manager's hierarchy starting from modules,
// then descending into packages, then into individual entries, and finally
// into the dependencies of each entry. For each element, it prints a
// structured line containing the element type, full path, unique ID, and
// type/status string, using indentation markers to visually represent the
// hierarchical relationship between parent and child elements.
//
// The output hierarchy follows this structure:
//
//	Module (top-level project root)
//	  Package (logical grouping within a module)
//	    Entry (individual code construct: function, type, variable, etc.)
//	      Depend (dependency references from the entry)
//
// If any element retrieved from the manager is nil or reports itself as
// empty, it is skipped to avoid spurious output from stale or corrupted
// data references. The function always returns nil on success since output
// is written directly to os.Stdout via fmt.Fprintf.
func run(_ *spfcbr.Command, _ []string) error {
	var (
		ent audent.Entry
		wrt = &strings.Builder{}
	)

	for _, id := range lstIds {
		_, _ = wrt.WriteString("\n\n")
		ent = audpkg.GetDBManager().EntGet(id)

		if e := entry(wrt, "", ent, true, true); e != nil {
			_, _ = wrt.WriteString(fmt.Sprintf("error with id %d: %v\n", id, e)) // nolint
			continue
		}

		_, _ = wrt.WriteString("\n\n")
		_, _ = fmt.Fprint(os.Stdout, wrt.String())
		wrt.Reset()
	}

	return nil
}

func entry(wrt io.StringWriter, pfx string, ent audent.Entry, noDep, src bool) error {

	if ent == nil || ent.IsEmpty() {
		return errors.New("invalid entry")
	}

	_, _ = wrt.WriteString(fmt.Sprintf("%s- ID: %d\n", pfx, ent.GetID()))
	_, _ = wrt.WriteString(fmt.Sprintf("%s  Name: %s\n", pfx, ent.GetName()))
	_, _ = wrt.WriteString(fmt.Sprintf("%s  Package: %s\n", pfx, ent.GetPkgFullPath()))
	_, _ = wrt.WriteString(fmt.Sprintf("%s  Type: %s\n", pfx, ent.GetTypeString()))
	_, _ = wrt.WriteString(fmt.Sprintf("%s  Lang: %s\n", pfx, ent.GetLang()))
	_, _ = wrt.WriteString(fmt.Sprintf("%s  Status: %s\n", pfx, ent.GetStatus()))

	if in := ent.GetInputs(); len(in) > 0 {
		tc, _ := ent.GetType()
		switch tc {
		case audtps.EntryInterface:
			_, _ = wrt.WriteString(fmt.Sprintf("%s  Methods: \n", pfx))
		case audtps.EntryStruct:
			_, _ = wrt.WriteString(fmt.Sprintf("%s  Structs: \n", pfx))
		default:
			_, _ = wrt.WriteString(fmt.Sprintf("%s  Inputs Params: \n", pfx))
		}
		params(wrt, pfx+"  ", in)
	}

	if ot := ent.GetOutputs(); len(ot) > 0 {
		_, _ = wrt.WriteString(fmt.Sprintf("%s  Outputs Results: \n", pfx))
		params(wrt, pfx+"  ", ot)
	}

	if dp := ent.GetDepend(); noDep && len(dp) > 0 {
		_, _ = wrt.WriteString(fmt.Sprintf("%s  Dependencies: \n", pfx))
		for _, d := range dp {
			if e := entry(wrt, pfx+"  ", d, false, false); e != nil {
				_, _ = wrt.WriteString(fmt.Sprintf("%s  - error: %v\n", pfx, e))
			}
		}
	}

	if src {
		if p, e := ent.GetSource().Get(); e != nil {
			return fmt.Errorf("invalid source code: %w", e)
		} else {
			_, _ = wrt.WriteString(fmt.Sprintf("%s  Source Code: \n%s\n", pfx, string(p)))
		}
	}

	return nil
}

func params(wrt io.StringWriter, pfx string, prm map[int]audprm.Params) {
	var keys = slices.Collect(maps.Keys(prm))

	slices.Sort(keys)

	for _, i := range keys {
		_, _ = wrt.WriteString(fmt.Sprintf("%s- Type: %s\n", pfx, prm[i].GetTypeString()))
		_, _ = wrt.WriteString(fmt.Sprintf("%s  Index: %d\n", pfx, i))

		if s := prm[i].GetPackage(); len(s) > 0 {
			_, _ = wrt.WriteString(fmt.Sprintf("%s  Package: %s\n", pfx, s))
		}

		if s := prm[i].GetName(); len(s) > 0 {
			_, _ = wrt.WriteString(fmt.Sprintf("%s  Name: %s\n", pfx, s))
		}

		if s := prm[i].GetSummary(); len(s) > 0 {
			_, _ = wrt.WriteString(fmt.Sprintf("%s  Summary: %s\n", pfx, s))
		}

		if in := prm[i].GetInput(); len(in) > 0 {
			tc, _ := prm[i].GetType()
			switch tc {
			case audtps.EntryInterface:
				_, _ = wrt.WriteString(fmt.Sprintf("%s  Methods: \n", pfx))
			case audtps.EntryStruct:
				_, _ = wrt.WriteString(fmt.Sprintf("%s  Structs: \n", pfx))
			default:
				_, _ = wrt.WriteString(fmt.Sprintf("%s  Inputs Params: \n", pfx))
			}
			params(wrt, pfx+"  ", in)
		}

		if ot := prm[i].GetOutput(); len(ot) > 0 {
			_, _ = wrt.WriteString(fmt.Sprintf("%s  Outputs Results: \n", pfx))
			params(wrt, pfx+"  ", ot)
		}
	}
}

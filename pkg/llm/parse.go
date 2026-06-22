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

// Package llm provides an isolated, production-grade local engine interface for
// orchestrating multi-pass source code audits, structural cataloging, and automated
// security reviews leveraging high-performance local Language Models (LLMs) via Ollama.
//
// The package acts as a high-level abstraction layer, decoupling the business logic
// of code auditing from the underlying implementation details of prompt engineering,
// HTTP transport protocols, and JSON response unmarshaling.
package llm

import (
	"encoding/json"
	"errors"
	"fmt"

	audent "github.com/nabbar/auditor/pkg/data/entry"
	audids "github.com/nabbar/auditor/pkg/data/id"
	audprm "github.com/nabbar/auditor/pkg/data/params"
	audtps "github.com/nabbar/auditor/pkg/data/types"
)

// DTOs (Data Transfer Objects) mapping the expected JSON responses from the LLM.

// llmParam represents a parameter or field description returned by the LLM.
type llmParam struct {
	// Name is the identifier of the parameter or field.
	Name string `json:"name,omitempty"`

	// Type is the data type of the parameter or field.
	Type string `json:"type,omitempty"`

	// Package is the package qualifier for the type, if applicable.
	Package string `json:"package,omitempty"`

	// Summary is the natural language description of the parameter or field.
	Summary string `json:"summary,omitempty"`

	// Fields lists the fields of the struct.
	Fields map[int]llmParam `json:"fields,omitempty"`

	// Methods lists the methods of the interface.
	Methods map[int]llmParam `json:"methods,omitempty"`

	// ParamsInput lists the input parameters of the function.
	ParamsInput map[int]llmParam `json:"params_input,omitempty"`

	// ParamsOutput lists the output parameters of the function.
	ParamsOutput map[int]llmParam `json:"params_output,omitempty"`
}

// llmCustom represents a custom or primitive type description returned
// by the LLM.
type llmGeneric struct {
	// Summary is the natural language description of the custom type.
	Summary string `json:"summary,omitempty"`

	// ParamsInput lists the input parameters of the function.
	ParamsInput map[int]llmParam `json:"params_input,omitempty"`

	// ParamsOutput lists the output parameters of the function.
	ParamsOutput map[int]llmParam `json:"params_output,omitempty"`

	// Fields lists the fields of the struct.
	Fields map[int]llmParam `json:"fields,omitempty"`

	// Methods lists the methods of the interface.
	Methods map[int]llmParam `json:"methods,omitempty"`
}

// parseResult dispatches the LLM response to the appropriate parsing
// function based on the type of the analyzed code element (primitive,
// custom, struct, interface, or function). It identifies the response
// type by inspecting the top-level JSON keys and delegates to the
// corresponding parse method.
//
// Parameters:
//   - []byte: the raw LLM response as a JSON byte slice.
//   - audids.ID: the auditor entry ID associated with this LLM request.
//
// Returns an error if parsing fails.
func (o *mdl) parseResult(rsp []byte, id audids.ID, cod audtps.CodeType) error {
	var (
		err error
		key map[string]json.RawMessage
	)

	// Optimization: extract only top-level keys with json.RawMessage.
	// This avoids unmarshaling the entire JSON into a generic map interface
	// and allows us to inspect keys directly.
	if err = json.Unmarshal(rsp, &key); err != nil {
		o.uim.ErrorStackData("[parseResult] error unmarshalling json", string(rsp), err)
		return err
	}

	switch cod {
	case audtps.EntryFunction:
		return o.parseGeneric(rsp, id)
	case audtps.EntryStruct:
		return o.parseGeneric(rsp, id)
	case audtps.EntryInterface:
		return o.parseGeneric(rsp, id)
	case audtps.EntryPrimitive:
		return o.parseGeneric(rsp, id)
	case audtps.EntryCustom:
		return o.parseGeneric(rsp, id)
	case audtps.EntryConstant:
		return o.parseGeneric(rsp, id)
	case audtps.EntryVariable:
		return o.parseGeneric(rsp, id)
	default:
		return errors.New("llm payload inspection error")
	}
}

func (o *mdl) parseGeneric(result []byte, id audids.ID) error {
	var (
		err error
		mod llmGeneric
		ent audent.Entry
	)

	// Unmarshal the LLM response into the custom DTO
	if err = json.Unmarshal(result, &mod); err != nil {
		o.uim.ErrorStackData("[parseGeneric] error unmarshalling json", string(result), err)
		return err
	}

	// Retrieve the entry from the database
	if ent = o.dbm.EntGet(id); ent == nil || ent.IsEmpty() {
		err = errors.New("llm entry not found for id")
		o.uim.ErrorStack(fmt.Sprintf("[parseGeneric] cannot find entry for id: %d", id), err)
		return err
	}

	// Update the entry with the LLM summary and mark as analyzed
	ent.SetSummary(mod.Summary)

	if len(mod.Fields) > 0 {
		ent.SetInputs(o.parseParams(ent.GetInputs(), mod.Fields))
	}

	if len(mod.Methods) > 0 {
		ent.SetInputs(o.parseParams(ent.GetInputs(), mod.Methods))
	}

	if len(mod.ParamsInput) > 0 {
		ent.SetInputs(o.parseParams(ent.GetInputs(), mod.ParamsInput))
	}

	if len(mod.ParamsOutput) > 0 {
		ent.SetOutputs(o.parseParams(ent.GetOutputs(), mod.ParamsOutput))
	}

	// Persist the updated entry
	ent.SetStatusAnalyzed()
	o.dbm.EntAdd(ent)
	return nil
}

func (o *mdl) parseParams(prm map[int]audprm.Params, mod map[int]llmParam) map[int]audprm.Params {
	for i := range prm {
		if v, k := mod[i]; k {
			if len(v.Summary) > 0 {
				prm[i].SetSummary(v.Summary)
			}

			if len(v.Package) > 0 {
				prm[i].SetPackage(v.Package)
			}

			if len(v.Name) > 0 {
				prm[i].SetName(v.Name)
			}

			if len(v.Fields) > 0 {
				if s := prm[i].GetInput(); len(s) > 0 {
					prm[i].SetInput(o.parseParams(s, v.Fields))
				}
			}

			if len(v.Methods) > 0 {
				if s := prm[i].GetInput(); len(s) > 0 {
					prm[i].SetInput(o.parseParams(s, v.Methods))
				}
			}

			if len(v.ParamsInput) > 0 {
				if s := prm[i].GetInput(); len(s) > 0 {
					prm[i].SetInput(o.parseParams(s, v.ParamsInput))
				}
			}

			if len(v.ParamsOutput) > 0 {
				if s := prm[i].GetOutput(); len(s) > 0 {
					prm[i].SetOutput(o.parseParams(s, v.ParamsOutput))
				}
			}
		}
	}

	return prm
}

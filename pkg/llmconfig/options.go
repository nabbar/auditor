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

package llmconfig

import (
	apitps "github.com/nabbar/auditor/pkg/apitype"
	audtps "github.com/nabbar/auditor/pkg/data/types"
	audpkg "github.com/nabbar/auditor/pkg/generic"
)

// Analyze resolves the effective CfgEndpoint for code-analysis operations
// by walking the configuration hierarchy and merging each applicable layer.
// The layers are applied in strict precedence order, where later layers
// supersede earlier ones for any field they explicitly set.
//
// Merging precedence (lowest to highest):
//
//  1. Default global settings (Default.Host, Default.Auth, Default.Limit).
//  2. Default analyze overrides (Default.Analyze). These provide a global
//     fallback for analysis-specific parameters such as temperature or
//     maximum token count.
//  3. Language-specific settings from Lang[lng]. If the language is not
//     present in the map, the entry at audpkg.Unknown is used instead.
//  4. Language-specific analyze overrides (Lang[lng].Analyze). These
//     further refine the analysis parameters for the given language.
//  5. Code-type-specific settings from Lang[lng].Types[code]. If the code
//     type is not found, the entry at audtps.EntryNone is used as a catch-all
//     for that language.
//  6. Code-type-specific analyze overrides (Lang[lng].Types[code].Analyze).
//     This is the highest-precedence layer for analyze operations.
//
// At each layer the merge method performs a field-level overwrite: only
// non-zero, non-nil, and non-empty source values replace the corresponding
// destination fields. This means a language-level Limit that sets only
// MaxToken will leave Default.Limit.Temperature intact.
//
// Parameters:
//   - lng: the language identifier string (e.g. "go", "python").
//   - code: the code type identifier (e.g. audtps.EntryFunction, audtps.EntryStruct).
//
// Returns a pointer to the fully resolved CfgEndpoint with all applicable
// overrides applied in precedence order.
func (o Config) Analyze(lng string, code audtps.CodeType) *CfgEndpoint {
	// TODO: factor out the merge loop to reduce redundant code between Analyze
	// and Report. Both methods follow the same walking logic; a shared helper
	// that iterates over a configurable set of layers would eliminate duplication.
	// This would also simplify future extension (e.g., adding a 7th layer).
	var cfg = CfgEndpoint{
		Type:  apitps.ApiOllama,
		Host:  nil,
		Auth:  nil,
		Limit: nil,
	}

	// Layer 1: merge global default settings (API type, host, auth, limits).
	o.merge(&cfg, CfgEndpoint{
		Type:  o.Default.Type,
		Host:  o.Default.Host,
		Auth:  o.Default.Auth,
		Limit: o.Default.Limit,
	})

	// Layer 2: merge analyze-specific overrides from the global default.
	if o.Default.Analyze != nil {
		o.merge(&cfg, CfgEndpoint{
			Type:  o.Default.Analyze.Type,
			Host:  o.Default.Analyze.Host,
			Auth:  o.Default.Analyze.Auth,
			Limit: o.Default.Analyze.Limit,
		})
	}

	// Layer 3-4: merge language-specific settings and analyze overrides.
	// If the requested language is not found, fall back to the Unknown bucket.
	// Layer 5-6: merge code-type-specific settings and analyze overrides.
	// If the code type is not found, fall back to the EntryNone catch-all.
	if l, k := o.Lang[lng]; k {
		// Layer 3: merge language-level settings.
		o.merge(&cfg, CfgEndpoint{
			Type:  l.Type,
			Host:  l.Host,
			Auth:  l.Auth,
			Limit: l.Limit,
		})

		// Layer 4: merge language-specific analyze overrides.
		if l.Analyze != nil {
			o.merge(&cfg, CfgEndpoint{
				Type:  l.Analyze.Type,
				Host:  l.Analyze.Host,
				Auth:  l.Analyze.Auth,
				Limit: l.Analyze.Limit,
			})
		}

		if c, k := l.Types[code]; k {
			// Layer 5: merge the code-type-specific settings.
			o.merge(&cfg, CfgEndpoint{
				Type:  c.Type,
				Host:  c.Host,
				Auth:  c.Auth,
				Limit: c.Limit,
			})

			// Layer 6: merge the code-type-specific analyze overrides.
			if c.Analyze != nil {
				o.merge(&cfg, CfgEndpoint{
					Type:  c.Analyze.Type,
					Host:  c.Analyze.Host,
					Auth:  c.Analyze.Auth,
					Limit: c.Analyze.Limit,
				})
			}
		} else if c, k = l.Types[audtps.EntryNone]; k {
			// Code type not found; use the catch-all EntryNone settings.
			o.merge(&cfg, CfgEndpoint{
				Type:  c.Type,
				Host:  c.Host,
				Auth:  c.Auth,
				Limit: c.Limit,
			})

			if c.Analyze != nil {
				o.merge(&cfg, CfgEndpoint{
					Type:  c.Analyze.Type,
					Host:  c.Analyze.Host,
					Auth:  c.Analyze.Auth,
					Limit: c.Analyze.Limit,
				})
			}
		}
	} else if l, k = o.Lang[audpkg.Unknown]; k {
		// Language not found; fall back to the Unknown bucket.
		o.merge(&cfg, CfgEndpoint{
			Type:  l.Type,
			Host:  l.Host,
			Auth:  l.Auth,
			Limit: l.Limit,
		})

		if l.Analyze != nil {
			o.merge(&cfg, CfgEndpoint{
				Type:  l.Analyze.Type,
				Host:  l.Analyze.Host,
				Auth:  l.Analyze.Auth,
				Limit: l.Analyze.Limit,
			})
		}

		if c, k := l.Types[code]; k {
			o.merge(&cfg, CfgEndpoint{
				Type:  c.Type,
				Host:  c.Host,
				Auth:  c.Auth,
				Limit: c.Limit,
			})

			if c.Analyze != nil {
				o.merge(&cfg, CfgEndpoint{
					Type:  c.Analyze.Type,
					Host:  c.Analyze.Host,
					Auth:  c.Analyze.Auth,
					Limit: c.Analyze.Limit,
				})
			}
		} else if c, k = l.Types[audtps.EntryNone]; k {
			o.merge(&cfg, CfgEndpoint{
				Type:  c.Type,
				Host:  c.Host,
				Auth:  c.Auth,
				Limit: c.Limit,
			})

			if c.Analyze != nil {
				o.merge(&cfg, CfgEndpoint{
					Type:  c.Analyze.Type,
					Host:  c.Analyze.Host,
					Auth:  c.Analyze.Auth,
					Limit: c.Analyze.Limit,
				})
			}
		}
	}

	return &cfg
}

// Report resolves the effective CfgEndpoint for report-generation operations
// by walking the configuration hierarchy and merging each applicable layer.
// The layers are applied in strict precedence order, where later layers
// supersede earlier ones for any field they explicitly set. The report name
// adds an additional dimension: at each level, a report-specific CfgEndpoint
// is checked and merged if present.
//
// Merging precedence (lowest to highest):
//
//  1. Default global settings (Default.Host, Default.Auth, Default.Limit).
//  2. Default report overrides for the given report name (Default.Report[name]).
//     If the exact name is not found, the audpkg.Unknown report entry is used
//     as a catch-all for any report not explicitly configured.
//  3. Language-specific settings from Lang[lng]. If the language is not
//     present in the map, the entry at audpkg.Unknown is used instead.
//  4. Language-specific report overrides (Lang[lng].Report[name]). If the
//     exact report name is not found, the Unknown report entry is used.
//  5. Code-type-specific settings from Lang[lng].Types[code]. If the code
//     type is not found, the entry at audtps.EntryNone is used as a catch-all
//     for that language. If a code type is found, its per-report overrides
//     are also resolved by name or Unknown.
//  6. Code-type-specific report overrides (Lang[lng].Types[code].Report[name]).
//     This is the highest-precedence layer for report operations.
//
// At each layer the merge method performs a field-level overwrite: only
// non-zero, non-nil, and non-empty source values replace the corresponding
// destination fields. This means a language-level Limit that sets only
// MaxToken will leave Default.Limit.Temperature intact.
//
// Parameters:
//   - lng: the language identifier string (e.g. "go", "python").
//   - code: the code type identifier (e.g. audtps.EntryFunction, audtps.EntryStruct).
//   - name: the report name identifier (e.g. "security", "quality").
//
// Returns a pointer to the fully resolved CfgEndpoint with all applicable
// overrides applied in precedence order.
func (o Config) Report(lng string, code audtps.CodeType, name string) *CfgEndpoint {
	// TODO: factor out the merge loop to reduce redundant code between Analyze
	// and Report. Both methods follow the same walking logic; a shared helper
	// that iterates over a configurable set of layers would eliminate duplication.
	// This would also simplify future extension (e.g., adding a 7th layer).
	var cfg = CfgEndpoint{
		Type:  apitps.ApiOllama,
		Host:  nil,
		Auth:  nil,
		Limit: nil,
	}

	// Layer 1: merge global default settings (API type, host, auth, limits).
	o.merge(&cfg, CfgEndpoint{
		Type:  o.Default.Type,
		Host:  o.Default.Host,
		Auth:  o.Default.Auth,
		Limit: o.Default.Limit,
	})

	// Layer 2: merge report-specific overrides from the global default.
	// If no entry matches the exact report name, fall back to the Unknown
	// report entry which serves as a catch-all for any unrecognized report.
	if len(o.Default.Report) > 0 {
		if v, k := o.Default.Report[name]; k {
			o.merge(&cfg, CfgEndpoint{
				Type:  v.Type,
				Host:  v.Host,
				Auth:  v.Auth,
				Limit: v.Limit,
			})
		} else if v, k = o.Default.Report[audpkg.Unknown]; k {
			o.merge(&cfg, CfgEndpoint{
				Type:  v.Type,
				Host:  v.Host,
				Auth:  v.Auth,
				Limit: v.Limit,
			})
		}
	}

	// Layer 3-6: walk the language -> report -> code type -> report chain.
	// If the requested language is not found, fall back to the Unknown bucket.
	// If the code type is not found, fall back to the EntryNone catch-all.
	// At each level, the report-specific overrides are also resolved by name
	// or by the Unknown report entry.
	if l, k := o.Lang[lng]; k {
		// Layer 3: merge language-level settings.
		o.merge(&cfg, CfgEndpoint{
			Type:  l.Type,
			Host:  l.Host,
			Auth:  l.Auth,
			Limit: l.Limit,
		})

		// Layer 4: merge language-specific report overrides.
		// Fall back to the Unknown report entry if the named report is absent.
		if len(l.Report) > 0 {
			if v, k := l.Report[name]; k {
				o.merge(&cfg, CfgEndpoint{
					Type:  v.Type,
					Host:  v.Host,
					Auth:  v.Auth,
					Limit: v.Limit,
				})
			} else if v, k = l.Report[audpkg.Unknown]; k {
				o.merge(&cfg, CfgEndpoint{
					Type:  v.Type,
					Host:  v.Host,
					Auth:  v.Auth,
					Limit: v.Limit,
				})
			}
		}

		if c, k := l.Types[code]; k {
			// Layer 5: merge the code-type-specific settings.
			o.merge(&cfg, CfgEndpoint{
				Type:  c.Type,
				Host:  c.Host,
				Auth:  c.Auth,
				Limit: c.Limit,
			})

			// Layer 6: merge the code-type-specific report overrides.
			// Fall back to the Unknown report entry if the named report is absent.
			if len(c.Report) > 0 {
				if v, k := c.Report[name]; k {
					o.merge(&cfg, CfgEndpoint{
						Type:  v.Type,
						Host:  v.Host,
						Auth:  v.Auth,
						Limit: v.Limit,
					})
				} else if v, k = c.Report[audpkg.Unknown]; k {
					o.merge(&cfg, CfgEndpoint{
						Type:  v.Type,
						Host:  v.Host,
						Auth:  v.Auth,
						Limit: v.Limit,
					})
				}
			}
		} else if c, k = l.Types[audtps.EntryNone]; k {
			// Code type not found; merge the catch-all EntryNone settings.
			o.merge(&cfg, CfgEndpoint{
				Type:  c.Type,
				Host:  c.Host,
				Auth:  c.Auth,
				Limit: c.Limit,
			})

			if len(c.Report) > 0 {
				if v, k := c.Report[name]; k {
					o.merge(&cfg, CfgEndpoint{
						Type:  v.Type,
						Host:  v.Host,
						Auth:  v.Auth,
						Limit: v.Limit,
					})
				} else if v, k = c.Report[audpkg.Unknown]; k {
					o.merge(&cfg, CfgEndpoint{
						Type:  v.Type,
						Host:  v.Host,
						Auth:  v.Auth,
						Limit: v.Limit,
					})
				}
			}
		}
	} else if l, k = o.Lang[audpkg.Unknown]; k {
		// Language not found; fall back to the Unknown bucket.
		o.merge(&cfg, CfgEndpoint{
			Type:  l.Type,
			Host:  l.Host,
			Auth:  l.Auth,
			Limit: l.Limit,
		})

		if len(l.Report) > 0 {
			if v, k := l.Report[name]; k {
				o.merge(&cfg, CfgEndpoint{
					Type:  v.Type,
					Host:  v.Host,
					Auth:  v.Auth,
					Limit: v.Limit,
				})
			} else if v, k = l.Report[audpkg.Unknown]; k {
				o.merge(&cfg, CfgEndpoint{
					Type:  v.Type,
					Host:  v.Host,
					Auth:  v.Auth,
					Limit: v.Limit,
				})
			}
		}

		if c, k := l.Types[code]; k {
			o.merge(&cfg, CfgEndpoint{
				Type:  c.Type,
				Host:  c.Host,
				Auth:  c.Auth,
				Limit: c.Limit,
			})

			if len(c.Report) > 0 {
				if v, k := c.Report[name]; k {
					o.merge(&cfg, CfgEndpoint{
						Type:  v.Type,
						Host:  v.Host,
						Auth:  v.Auth,
						Limit: v.Limit,
					})
				} else if v, k = c.Report[audpkg.Unknown]; k {
					o.merge(&cfg, CfgEndpoint{
						Type:  v.Type,
						Host:  v.Host,
						Auth:  v.Auth,
						Limit: v.Limit,
					})
				}
			}
		} else if c, k = l.Types[audtps.EntryNone]; k {
			o.merge(&cfg, CfgEndpoint{
				Type:  c.Type,
				Host:  c.Host,
				Auth:  c.Auth,
				Limit: c.Limit,
			})

			if len(c.Report) > 0 {
				if v, k := c.Report[name]; k {
					o.merge(&cfg, CfgEndpoint{
						Type:  v.Type,
						Host:  v.Host,
						Auth:  v.Auth,
						Limit: v.Limit,
					})
				} else if v, k = c.Report[audpkg.Unknown]; k {
					o.merge(&cfg, CfgEndpoint{
						Type:  v.Type,
						Host:  v.Host,
						Auth:  v.Auth,
						Limit: v.Limit,
					})
				}
			}
		}
	}

	return &cfg
}

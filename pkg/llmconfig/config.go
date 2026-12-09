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

// Package llmconfig provides configuration types and merge logic for LLM
// (Large Language Model) endpoint settings. It defines a hierarchical
// configuration hierarchy that allows global defaults to be progressively
// overridden by language-specific, code-type-specific, and operation-specific
// settings. The merge behavior is field-level: only non-zero, non-nil, and
// non-empty source values override the corresponding destination fields, which
// enables partial overrides and explicit clearing of individual sub-fields.
//
// Configuration is structured in layers:
//
//  1. Default (CfgDefault) -- global base applied to every LLM request.
//  2. Language (CfgLang) -- per-language overrides keyed by language identifier.
//  3. Code type (CfgLangTypes) -- per-code-construct overrides within a given
//     language.  Supported code types include functions, structs, interfaces,
//     etc.
//  4. Operation (CfgEndpoint) -- per-operation overrides (analyze, report).
//
// Two public methods, Analyze and Report, walk this hierarchy and return a
// fully resolved *CfgEndpoint for the requested language, code type, and (for
// Report) report name. Missing entries fall back to Unknown or EntryNone
// buckets defined in audpkg and audtps respectively.
package llmconfig

import (
	apitps "github.com/nabbar/auditor/pkg/apitype"
	audast "github.com/nabbar/auditor/pkg/ast"
	audtps "github.com/nabbar/auditor/pkg/data/types"
	libdur "github.com/nabbar/golib/duration"
)

// Config is the top-level LLM configuration. It holds a global default
// configuration block and an optional map of per-language overrides indexed
// by the language identifier string. The effective configuration for any
// LLM call is resolved by walking the hierarchy from Default through the
// matching Lang entry, then through any code-type entry within that language,
// and finally through any operation-specific CfgEndpoint override.
type Config struct {
	// Default is the base configuration applied to all LLM operations unless
	// a more specific layer (language, code type, operation) provides an
	// override for the same field.
	Default CfgDefault `json:"default" yaml:"default" toml:"default"`

	// Lang is a map from language identifiers (e.g. "go", "python", "java")
	// to per-language configuration overrides. When a language is not present
	// in this map, the Analyze and Report methods fall back to the entry in
	// the audpkg.Unknown bucket.
	Lang map[string]CfgLang `json:"lang" yaml:"lang" toml:"lang"`
}

// CfgDefault holds the global default LLM configuration. It provides the
// base endpoint type, host, authentication, and request-limiting parameters
// that apply to every LLM call unless overridden by a more specific layer
// (language, code type, or operation). When this layer is fully populated,
// callers can reach a working configuration without consulting Lang.
//
// The Analyze and Report fields allow operation-specific overrides at the
// global level. For example, the analyze operation may use a lower
// temperature than the general default, and specific report types may target
// a different model or endpoint.
type CfgDefault struct {
	// Type is the LLM endpoint API type (e.g. ApiOllama, ApiOpenAI).
	// It selects the protocol and request format used to talk to the model.
	Type apitps.ApiType `json:"type" yaml:"type" toml:"type"`

	// Host is the base endpoint configuration, including the server
	// hostname, model name, request timeout, and any extra options passed
	// to the LLM provider as custom parameters.
	Host *apitps.Config `json:"api" yaml:"api" toml:"api"`

	// Auth defines the authentication credentials for LLM API calls.
	// Exactly one of Basic, Api, or Oauth must be non-nil when Auth is
	// non-nil; mixing multiple methods is not supported.
	Auth *CfgAuth `json:"auth" yaml:"auth" toml:"auth"`

	// Limit defines the request parameters that govern rate limiting,
	// token budgets, and sampling behavior (temperature, max tokens).
	Limit *CfgLimit `json:"limit" yaml:"limit" toml:"limit"`

	// Analyze provides an optional CfgEndpoint that overrides the default
	// settings exclusively for code-analysis LLM calls. This allows a
	// lower temperature or a dedicated model for deterministic output.
	Analyze *CfgEndpoint `json:"analyze" yaml:"analyze" toml:"analyze"`

	// Report is a map from report names (e.g. "security", "quality") to
	// their own CfgEndpoint, allowing each report generator to use a
	// different model, endpoint, or authentication method.
	Report map[string]CfgEndpoint `json:"report" yaml:"report" toml:"report"`
}

// CfgLang holds per-language LLM configuration overrides. It allows a
// specific programming language to use a distinct endpoint, model, or
// authentication method from the global default. When the Analyze or Report
// methods walk the hierarchy, the CfgLang entry for the matching language
// identifier supersedes CfgDefault for any field it sets.
//
// The Types map further refines the configuration per code construct within
// the language. For example, Go functions and structs might use different
// token limits or models.
type CfgLang struct {
	// Lang is the language identifier string (e.g. "go", "python"). It must
	// match the key used in the Config.Lang map.
	Lang string `json:"lang" yaml:"lang" toml:"lang"`

	// Type is the LLM endpoint API type for this language. If zero, the
	// default Type from CfgDefault is inherited.
	Type apitps.ApiType `json:"type" yaml:"type" toml:"type"`

	// Host is the endpoint configuration for this language. It can override
	// the hostname, model name, timeout, or additional options.
	Host *apitps.Config `json:"api" yaml:"api" toml:"api"`

	// Auth defines the authentication method used for this language's
	// LLM requests. It may differ from the global default.
	Auth *CfgAuth `json:"auth" yaml:"auth" toml:"auth"`

	// Limit defines the request parameters for this language, including
	// token limits, temperature, and rate limiting.
	Limit *CfgLimit `json:"limit" yaml:"limit" toml:"limit"`

	// Analyze provides an optional CfgEndpoint that overrides the default
	// settings exclusively for code-analysis LLM calls within this language.
	Analyze *CfgEndpoint `json:"analyze" yaml:"analyze" toml:"analyze"`

	// Report is a map from report names to their own CfgEndpoint, allowing
	// each report generator within this language to use a different model,
	// endpoint, or authentication method.
	Report map[string]CfgEndpoint `json:"report" yaml:"report" toml:"report"`

	// Types is a map from code type identifiers (e.g. EntryFunction,
	// EntryStruct) to per-type configuration overrides. This allows
	// different code constructs to use distinct endpoints, models, or
	// authentication methods within the same language.
	Types map[audtps.CodeType]CfgLangTypes `json:"types" yaml:"types" toml:"types"`
}

// CfgLangTypes holds per-code-type LLM configuration overrides within a
// specific language. It allows different code constructs (e.g. functions,
// structs, interfaces) to use distinct endpoints, models, or authentication
// methods from the language-level default. This layer sits between CfgLang
// and CfgEndpoint in the hierarchy, so any non-zero field here overrides
// the same field inherited from CfgLang.
type CfgLangTypes struct {
	// Lang is the language identifier that this type entry belongs to.
	Lang string `json:"lang" yaml:"lang" toml:"lang"`

	// Code is the code type identifier (e.g. EntryFunction, EntryStruct).
	// It must match one of the audtps.CodeType constants.
	Code audtps.CodeType `json:"code" yaml:"code" toml:"code"`

	// Type is the LLM endpoint API type for this code type. If zero, the
	// Type from CfgLang is inherited.
	Type apitps.ApiType `json:"type" yaml:"type" toml:"type"`

	// Host is the endpoint configuration for this code type. It can override
	// the hostname, model name, timeout, or additional options defined at the
	// language level.
	Host *apitps.Config `json:"api" yaml:"api" toml:"api"`

	// Auth defines the authentication method used for LLM requests targeting
	// this code type.
	Auth *CfgAuth `json:"auth" yaml:"auth" toml:"auth"`

	// Limit defines the request parameters for this code type, including
	// token limits, temperature, and rate limiting.
	Limit *CfgLimit `json:"limit" yaml:"limit" toml:"limit"`

	// Analyze provides an optional CfgEndpoint that overrides the default
	// settings exclusively for code-analysis LLM calls within this code type.
	Analyze *CfgEndpoint `json:"analyze" yaml:"analyze" toml:"analyze"`

	// Report is a map from report names to their own CfgEndpoint, allowing
	// each report generator within this code type to use a different model,
	// endpoint, or authentication method.
	Report map[string]CfgEndpoint `json:"report" yaml:"report" toml:"report"`
}

// CfgEndpoint holds configuration overrides specific to a single LLM
// operation (e.g. analyze, report). It encapsulates the complete set of
// parameters needed for a request: API type, endpoint host, authentication,
// and request limits. CfgEndpoint is merged into a resolved configuration
// layer-by-layer; only non-zero fields from the source override the
// destination.
type CfgEndpoint struct {
	// Type is the LLM endpoint API type (e.g. ApiOllama, ApiOpenAI).
	// It determines the request format and protocol.
	Type apitps.ApiType `json:"type" yaml:"type" toml:"type"`

	// Host is the endpoint configuration, including hostname, model name,
	// request timeout, and additional provider-specific options.
	Host *apitps.Config `json:"api" yaml:"api" toml:"api"`

	// Auth defines the authentication credentials for this operation.
	Auth *CfgAuth `json:"auth" yaml:"auth" toml:"auth"`

	// Limit defines the request parameters, including token limits,
	// temperature, and rate limiting.
	Limit *CfgLimit `json:"limit" yaml:"limit" toml:"limit"`
}

// CfgLimit defines the request parameters and rate-limiting thresholds for
// LLM calls. It controls how aggressively the LLM endpoint is asked for
// results and how much output is allowed per call or per time window.
type CfgLimit struct {
	// MaxToken is the maximum number of tokens allowed in a single LLM
	// response. A value of 0 means no explicit limit is imposed.
	MaxToken uint16 `json:"maxToken" yaml:"maxToken" toml:"maxToken"`

	// Temperature controls the randomness of the LLM output. Higher values
	// (up to 1.0) produce more diverse results; lower values (near 0.0)
	// produce more deterministic output. A value of 0 inherits the default.
	Temperature float32 `json:"temperature" yaml:"temperature" toml:"temperature"`

	// MaxReqSecond is the maximum number of requests allowed per second to
	// the LLM endpoint. A value of 0 means no rate limit is enforced.
	MaxReqSecond uint16 `json:"max-request-second" yaml:"max-request-second" toml:"max-request-second"`

	// MaxReqTokHour is the maximum number of tokens consumed in requests
	// per hour across all LLM calls. A value of 0 means no limit is set.
	MaxReqTokHour uint64 `json:"max-request-token-hour" yaml:"max-request-token-hour" toml:"max-request-token-hour"`

	// MaxRespTokHour is the maximum number of tokens produced in responses
	// per hour across all LLM calls. A value of 0 means no limit is set.
	MaxRespTokHour uint64 `json:"max-response-token-hour" yaml:"max-response-token-hour" toml:"max-response-token-hour"`
}

// CfgAuth defines the authentication method used for LLM API requests.
// It supports three authentication schemes: HTTP Basic (username/password),
// API key, and OAuth 2.0. Exactly one of Basic, Api, or Oauth should be
// non-nil; mixing multiple schemes is not supported and should be avoided.
type CfgAuth struct {
	// Basic holds credentials for HTTP Basic authentication. Both Username
	// and Password must be non-empty for this scheme to be effective.
	Basic *AuthBasic `json:"basic" yaml:"basic" toml:"basic"`

	// Api holds credentials for API key authentication. The ApiKey must be
	// non-empty for this scheme to be effective.
	Api *AuthAPI `json:"api" yaml:"api" toml:"api"`

	// Oauth holds credentials for OAuth 2.0 authentication. All required
	// fields (LoginUri, ClientId, SecretId, GrantType) must be non-empty
	// for this scheme to be effective.
	Oauth *AuthOauth `json:"oauth" yaml:"oauth" toml:"oauth"`
}

// AuthBasic holds HTTP Basic authentication credentials consisting of a
// username and a password. These credentials are sent as Base64-encoded
// credentials in the Authorization header of each LLM request.
type AuthBasic struct {
	// Username is the authentication username sent with each request.
	Username string `json:"username" yaml:"username" toml:"username"`

	// Password is the authentication password sent with each request.
	// In practice this should not be stored in plain text; consider
	// sourcing it from a secrets manager or environment variable.
	Password string `json:"password" yaml:"password" toml:"password"`
}

// AuthAPI holds API key credentials. The key is typically sent as a
// custom header or query parameter, depending on the LLM provider's
// specification.
type AuthAPI struct {
	// ApiKey is the bearer token or API key used for authentication.
	// It is injected into requests according to the LLM provider's
	// convention.
	ApiKey string `json:"api-key" yaml:"api-key" toml:"api-key"`
}

// AuthOauth holds OAuth 2.0 authentication credentials. It supports the
// standard OAuth 2.0 flows (client_credentials, authorization_code, etc.)
// by exchanging a client identifier and secret for an access token at the
// LoginUri endpoint.
type AuthOauth struct {
	// LoginUri is the URL of the OAuth 2.0 token endpoint where the
	// client will exchange credentials for an access token.
	LoginUri string `json:"login-uri" yaml:"login-uri" toml:"login-uri"`

	// TimeoutLogin is the maximum duration allowed for the OAuth 2.0
	// token exchange request. If the network call exceeds this duration
	// the operation is aborted.
	TimeoutLogin libdur.Duration `json:"timeout-login" yaml:"timeout-login" toml:"timeout-login"`

	// ClientId is the OAuth 2.0 client identifier (also called "client
	// ID") registered with the authorization server.
	ClientId string `json:"client-id" yaml:"client-id" toml:"client-id"`

	// SecretId is the OAuth 2.0 client secret used to authenticate the
	// client during token exchange.
	SecretId string `json:"secret-id" yaml:"secret-id" toml:"secret-id"`

	// GrantType is the OAuth 2.0 grant type requested by the client.
	// Common values include "client_credentials" for machine-to-machine
	// authentication and "authorization_code" for user-facing flows.
	GrantType string `json:"grant-type" yaml:"grant-type" toml:"grant-type"`
}

// merge performs a deep, field-level merge of cfg into res, writing
// only non-zero, non-nil, and non-empty source values over the
// corresponding destination fields. This selective overwrite strategy
// allows partial overrides: a caller can supply a source CfgEndpoint with
// only a few populated fields and the remaining fields in the destination
// are left unchanged.
//
// When any sub-structure pointer is non-nil in the source (e.g. cfg.Host
// or cfg.Auth), the corresponding pointer in the destination is reset to
// a zero-value instance before copying non-empty source fields. This
// enables callers to explicitly clear individual sub-fields: for example,
// providing a non-nil cfg.Host with an empty Model will clear the
// destination model name even though the destination previously had an
// effective model.
//
// Parameters:
//   - res: the destination CfgEndpoint whose fields are updated in place.
//   - cfg: the source CfgEndpoint carrying override values to be merged.
func (o Config) merge(res *CfgEndpoint, cfg CfgEndpoint) {
	// Merge the endpoint type and host configuration.
	if cfg.Host != nil {
		res.Type = cfg.Type

		// Reset the destination host to a zero-value Config so that non-empty
		// source fields are copied selectively; this allows callers to clear
		// individual sub-fields (e.g., model name or timeout) by providing
		// an empty string in the source while still keeping the cfg.Host
		// non-nil.
		res.Host = &apitps.Config{}

		if cfg.Host.Hostname != "" {
			res.Host.Hostname = cfg.Host.Hostname
		}

		if cfg.Host.Model != "" {
			res.Host.Model = cfg.Host.Model
		}

		if cfg.Host.Timeout > 0 {
			res.Host.Timeout = cfg.Host.Timeout
		}

		// Copy non-empty provider-specific options from source.
		if len(cfg.Host.Options) > 0 {
			res.Host.Options = make(map[string]interface{})
			for k, v := range cfg.Host.Options {
				res.Host.Options[k] = v
			}
		}
	}

	// Merge authentication credentials.
	if cfg.Auth != nil {
		// Reset the destination auth to a zero-value CfgAuth so that a non-nil
		// source can selectively clear individual auth fields or switch the
		// authentication scheme mid-merge.
		res.Auth = &CfgAuth{}

		if cfg.Auth.Api != nil {
			if cfg.Auth.Api.ApiKey != "" {
				res.Auth.Api = &AuthAPI{
					ApiKey: cfg.Auth.Api.ApiKey,
				}
			}
		} else if cfg.Auth.Basic != nil {
			// HTTP Basic authentication requires at least one of Username or
			// Password to be non-empty to be considered effective.
			if cfg.Auth.Basic.Username != "" || cfg.Auth.Basic.Password != "" {
				res.Auth.Basic = &AuthBasic{}
				if cfg.Auth.Basic.Username != "" {
					res.Auth.Basic.Username = cfg.Auth.Basic.Username
				}
				if cfg.Auth.Basic.Password != "" {
					res.Auth.Basic.Password = cfg.Auth.Basic.Password
				}
			}
		} else if cfg.Auth.Oauth != nil {
			// OAuth 2.0 authentication requires at least one of LoginUri,
			// ClientId, or SecretId to be non-empty to be considered effective.
			if cfg.Auth.Oauth.LoginUri != "" || cfg.Auth.Oauth.ClientId != "" || cfg.Auth.Oauth.SecretId != "" {
				res.Auth.Oauth = &AuthOauth{}
				if cfg.Auth.Oauth.LoginUri != "" {
					res.Auth.Oauth.LoginUri = cfg.Auth.Oauth.LoginUri
				}
				if cfg.Auth.Oauth.ClientId != "" {
					res.Auth.Oauth.ClientId = cfg.Auth.Oauth.ClientId
				}
				if cfg.Auth.Oauth.SecretId != "" {
					res.Auth.Oauth.SecretId = cfg.Auth.Oauth.SecretId
				}
				if cfg.Auth.Oauth.GrantType != "" {
					res.Auth.Oauth.GrantType = cfg.Auth.Oauth.GrantType
				}
				if cfg.Auth.Oauth.TimeoutLogin > 0 {
					res.Auth.Oauth.TimeoutLogin = cfg.Auth.Oauth.TimeoutLogin
				}
			}
		}
	}

	// Merge request limitation and rate-limiting parameters.
	if cfg.Limit != nil {
		// Reset the destination limit to a zero-value CfgLimit so that a
		// non-nil source can selectively clear individual sub-fields such as
		// MaxToken or MaxReqSecond for this layer.
		res.Limit = &CfgLimit{}

		if cfg.Limit.MaxToken != 0 {
			res.Limit.MaxToken = cfg.Limit.MaxToken
		}
		if cfg.Limit.MaxReqSecond != 0 {
			res.Limit.MaxReqSecond = cfg.Limit.MaxReqSecond
		}
		if cfg.Limit.MaxReqTokHour != 0 {
			res.Limit.MaxReqTokHour = cfg.Limit.MaxReqTokHour
		}
		if cfg.Limit.MaxRespTokHour != 0 {
			res.Limit.MaxRespTokHour = cfg.Limit.MaxRespTokHour
		}
		if cfg.Limit.Temperature != 0 {
			res.Limit.Temperature = cfg.Limit.Temperature
		}
	}
}

// Example returns a sample Config pre-populated with realistic default
// values and per-language overrides. It is intended for development and
// testing purposes, and demonstrates how the configuration hierarchy can
// be structured with global defaults, language-specific overrides, and
// per-code-type fine-grained settings.
//
// The returned configuration includes:
//   - A global Ollama endpoint defaulting to the "llama3" model.
//   - Per-language settings for Go using the "codellama" model and a
//     higher token budget.
//   - An analyze operation with a lower temperature for deterministic output.
//   - A "security" report that uses a dedicated model ("llama3:instruct").
//   - A Go code-type override for EntryFunction with a reduced token budget.
func Example() *Config {
	return &Config{
		Default: CfgDefault{
			Type: apitps.ApiOllama,
			Host: &apitps.Config{
				Hostname: "http://localhost:11434",
				Model:    "llama3",
				Timeout:  libdur.Seconds(30),
			},
			Auth: &CfgAuth{
				Api: &AuthAPI{
					ApiKey: "votre-cle-api-secrete", // #nosec
				},
			},
			Limit: &CfgLimit{
				MaxToken:       2048,
				Temperature:    0.7,
				MaxReqSecond:   10,
				MaxReqTokHour:  100000,
				MaxRespTokHour: 50000,
			},
			Analyze: &CfgEndpoint{
				Limit: &CfgLimit{
					// Lower temperature for deterministic code analysis output.
					Temperature: 0.2,
				},
			},
			Report: map[string]CfgEndpoint{
				"security": {
					Host: &apitps.Config{
						// Use an instruct-tuned model for security report generation.
						Model: "llama3:instruct",
					},
				},
			},
		},
		Lang: map[string]CfgLang{
			audast.LangGo.Code(): {
				Lang: audast.LangGo.Code(),
				Type: apitps.ApiOllama,
				Host: &apitps.Config{
					// Codellama is a code-specialized model for Go analysis.
					Model: "codellama",
				},
				Limit: &CfgLimit{
					MaxToken: 4096,
				},
				Analyze: &CfgEndpoint{
					Limit: &CfgLimit{
						// Even lower temperature for Go-specific analysis to
						// further reduce stochastic variability.
						Temperature: 0.1,
					},
				},
				Types: map[audtps.CodeType]CfgLangTypes{
					audtps.EntryFunction: {
						Lang: audast.LangGo.Code(),
						Code: audtps.EntryFunction,
						Limit: &CfgLimit{
							// Functions tend to be shorter, so a smaller token
							// budget is sufficient.
							MaxToken: 2048,
						},
					},
				},
			},
		},
	}
}

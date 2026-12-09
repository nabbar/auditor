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

// Package apitype defines the API type enumeration and related utilities for
// identifying, converting, and interacting with different AI/LLM API providers.
//
// The package provides a unified interface to construct HTTP requests and process
// HTTP responses across multiple LLM backends: Ollama, OpenAI, GitHub Copilot,
// Anthropic, Google Gemini, and Mistral. Each backend has its own request/response
// structure, but the package abstracts these differences behind a common ApiType
// enumeration and the Request/Response methods on ApiType.
//
// The package also includes a token estimation heuristic (EstimateToken) that
// approximates the number of tokens in a byte buffer without requiring access
// to the actual tokenizer of each provider.
//
// Serialization is supported via JSON (MarshalJSON/UnmarshalJSON), CBOR
// (MarshalCBOR/UnmarshalCBOR), and binary (MarshalBinary/UnmarshalBinary)
// interfaces, making ApiType compatible with Go's standard marshaling
// infrastructure.
package apitype

import (
	"context"
	"errors"
	"net/http"

	libdur "github.com/nabbar/golib/duration"
)

const (
	// optNumPredict is the key for the number of predicted tokens option in the
	// LLM request options map. It is used by the Ollama and Anthropic backends
	// to control the maximum number of output tokens.
	optNumPredict = "num_predict"

	// optTemperature is the key for the temperature option in the LLM request
	// options map. It controls the randomness of the model output: higher values
	// increase diversity, lower values make output more deterministic.
	optTemperature = "temperature"

	// pthOllama is the Ollama API endpoint path for generating text. The full
	// URL is constructed by joining the hostname with this path.
	pthOllama = "/api/generate"

	// pthOpenAI is the OpenAI API endpoint path for chat completions. The full
	// URL is constructed by joining the hostname with this path.
	pthOpenAI = "/v1/chat/completions"

	// pthAnthropic is the Anthropic API endpoint path for the Messages endpoint.
	// The full URL is constructed by joining the hostname with this path.
	pthAnthropic = "/v1/messages"

	// hrdContent is the HTTP header name for Content-Type.
	hrdContent = "Content-Type"

	// hrdAccept is the HTTP header name for Accept.
	hrdAccept = "Accept"

	// hrdJson is the MIME type for JSON content, used as the value for both
	// Content-Type and Accept headers when communicating with LLM APIs.
	hrdJson = "application/json"

	// hrdAntVersion is the HTTP header name used by Anthropic to specify the API
	// version. This header is required by Anthropic to indicate which API version
	// the client is targeting.
	hrdAntVersion = "anthropic-version"

	// valAntVersion is the API version value sent in the hrdAntVersion header.
	// It specifies the date-based version of the Anthropic API being used.
	valAntVersion = "2023-06-01"
)

// Config holds the configuration parameters required to connect to an LLM API
// endpoint. It includes the hostname, model identifier, request timeout, and
// optional parameters that can be passed to the API.
//
// The Options map is provider-specific: "num_predict" controls the maximum
// output tokens (used by Ollama and Anthropic), and "temperature" controls
// sampling randomness (used by all providers that support it).
type Config struct {
	// Hostname is the base URL or hostname of the LLM endpoint. It must be a
	// valid URL scheme (e.g., "http://localhost:11434" or "https://api.openai.com").
	Hostname string `json:"hostname"`

	// Model is the LLM model identifier to use for requests. The exact model
	// name depends on the provider (e.g., "gpt-4o" for OpenAI, "claude-3-5-sonnet"
	// for Anthropic, "llama3.1" for Ollama).
	Model string `json:"model"`

	// Timeout is the maximum duration allowed for a single LLM request. If the
	// request does not complete within this duration, the context will be
	// cancelled.
	Timeout libdur.Duration `json:"timeout"`

	// Options is a map of optional parameters that can be passed to the API.
	// Common keys include "num_predict" (number of predicted tokens) and
	// "temperature" (sampling temperature). The values can be any numeric type
	// (int, uint, float) and will be cast safely during request construction.
	Options map[string]any `json:"options"`
}

// String returns the human-readable string representation of the ApiType.
// This implements the fmt.Stringer interface, allowing ApiType to be used
// directly with fmt.Printf and related formatting functions. The returned
// strings are: "Ollama", "OpenAI", "Copilot", "Anthropic", "Gemini", "Mistral".
func (o ApiType) String() string {
	switch o {
	case ApiOpenAI:
		return "OpenAI"
	case ApiCopilot:
		return "Copilot"
	case ApiAnthropic:
		return "Anthropic"
	case ApiGemini:
		return "Gemini"
	case ApiMistral:
		return "Mistral"
	default:
		return "Ollama"
	}
}

// Uint8 returns the ApiType value as a uint8. This is useful for serialization
// to compact binary formats or when interfacing with APIs that expect a uint8.
func (o ApiType) Uint8() uint8 {
	return uint8(o)
}

// Uint64 returns the ApiType value as a uint64. This is useful for serialization
// to 64-bit formats or when interfacing with APIs that expect a uint64.
func (o ApiType) Uint64() uint64 {
	return uint64(o)
}

// Int64 returns the ApiType value as an int64. This is useful for serialization
// to signed 64-bit formats or when interfacing with APIs that expect an int64.
func (o ApiType) Int64() int64 {
	return int64(o)
}

// Request constructs and returns an HTTP request for the specified API type,
// along with an estimated token count for the payload.
//
// It validates the input parameters (Config and payload) and delegates to the
// appropriate API-specific request builder. Currently, only the Ollama API
// is supported; all other API types return an error indicating they are not
// yet implemented.
//
// Parameters:
//   - ctx: the context for the request, used for cancellation and timeouts.
//   - cfg: the configuration for the API endpoint.
//   - prt: the payload bytes to send to the API.
//
// Returns:
//   - *http.Request: the constructed HTTP request.
//   - uint16: the estimated number of tokens in the payload.
//   - error: any error that occurred during request construction.
func (o ApiType) Request(ctx context.Context, cfg *Config, prt []byte) (*http.Request, uint16, error) {
	// Validate that the configuration is not nil
	if cfg == nil {
		return nil, 0, errors.New("api backend: nil Config")
	}

	// Validate that the payload is not empty
	if len(prt) < 1 {
		return nil, 0, errors.New("api backend: empty payload")
	}

	// Dispatch to the appropriate API-specific request builder based on the
	// ApiType. Currently, only Ollama is implemented; all other types return
	// a "not supported yet" error.
	switch o {
	case ApiOpenAI:
		return oaiRequest(ctx, cfg, prt)
	case ApiCopilot:
		return cplRequest(ctx, cfg, prt)
	case ApiAnthropic:
		return antRequest(ctx, cfg, prt)
	case ApiGemini:
		return gemRequest(ctx, cfg, prt)
	case ApiMistral:
		return mstRequest(ctx, cfg, prt)
	default:
		return olaRequest(ctx, cfg, prt)
	}
}

// Response processes the HTTP response from the API and extracts the token
// count and response body.
//
// It validates the input parameters (Config and response) and delegates to the
// appropriate API-specific response handler. Currently, only the Ollama API
// is supported; all other API types return an error indicating they are not
// yet implemented.
//
// Parameters:
//   - ctx: the context for the response processing.
//   - cfg: the configuration for the API endpoint.
//   - rsp: the HTTP response from the API.
//
// Returns:
//   - uint16: the number of tokens in the response.
//   - []byte: the response body bytes.
//   - error: any error that occurred during response processing.
func (o ApiType) Response(ctx context.Context, cfg *Config, rsp *http.Response) (uint16, []byte, error) {
	// Validate that the configuration is not nil
	if cfg == nil {
		return 0, nil, errors.New("api backend: nil Config")
	}

	// Validate that the response is not nil
	if rsp == nil {
		return 0, nil, errors.New("api backend: nil response")
	}

	// Dispatch to the appropriate API-specific response handler based on the
	// ApiType. Currently, only Ollama is implemented; all other types return
	// a "not supported yet" error.
	switch o {
	case ApiOpenAI:
		return oaiResponse(ctx, cfg, rsp)
	case ApiCopilot:
		return cplResponse(ctx, cfg, rsp)
	case ApiAnthropic:
		return antResponse(ctx, cfg, rsp)
	case ApiGemini:
		return gemResponse(ctx, cfg, rsp)
	case ApiMistral:
		return mstResponse(ctx, cfg, rsp)
	default:
		return olaResponse(ctx, cfg, rsp)
	}
}

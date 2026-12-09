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

// Package params models the parameter configurations of a code element,
// describing both the input and output parameters.
//
// A Params instance carries a code type that categorizes the parameter,
// an optional type string that qualifies it, an optional name, an optional
// external package name, a summary, and the input and output parameter
// configuration maps, each keyed by integer index.
//
// The parameters form a tree: a function signature is described by a map of
// parameter configurations, and each of them can in turn describe its own
// input and output parameters. This nesting allows the auditor to represent
// arbitrarily nested parameter structures, such as the parameters of a
// function that receives or returns parameterized types.
//
// # Types
//
// The public types exported by the package are:
//
//  - Params - the interface that encapsulates the state and behaviour of
//    a parameter configuration. It embeds json.Marshaler, json.Unmarshaler,
//    cbor.Marshaler, cbor.Unmarshaler, encoding.BinaryMarshaler,
//    encoding.BinaryUnmarshaler, and fmt.Stringer, so that every Params
//    value can be serialized and deserialized in JSON and CBOR formats,
//    can be serialized and deserialized in binary format (which delegates
//    to CBOR), and can produce a string representation via its String() method.
//
//  - FuncParams - a factory function type that creates and returns a new
//    Params instance. It is typically used by collections to lazily build
//    a missing element on demand, without requiring a direct dependency on
//    the concrete implementation. It is called without arguments and returns
//    a fully initialized Params value.
//
//  - Export - an intermediate struct used during serialization and
//    deserialization. It exposes seven fields: Name (string), Package
//    (string), Code (audtps.CodeType), Type (string), Sum (string), Input
//    (map[int]Export), and Output (map[int]Export). Its struct field tags
//    ensure consistent serialization across JSON and CBOR formats.
//
// # Constructors
//
// Two constructor functions are provided:
//
//  - New(srcType string, srcCode audtps.CodeType) - creates a new Params
//    instance initialized with the given type string and code type. The
//    name, the package, and the summary are set to empty strings, and the
//    input and output maps are initialized to nil.
//
//  - Empty() - creates a new Params instance with all fields at their zero
//    values. The code type is set to audtps.EntryNone, and the type string,
//    the name, the package, and the summary are empty. This constructor is
//    typically used to create a blank Params value before populating it
//    through the interface methods.
//
// # Methods
//
// The Params interface exposes the following methods:
//
//  - GetType() (audtps.CodeType, string) - returns the code type and the
//    associated type string. The code type represents the category or
//    classification of the parameter configuration, while the type string
//    provides additional contextual information about the type.
//
//  - GetTypeCode() audtps.CodeType - returns only the code type of the
//    parameter configuration, discarding the type string. Use this when
//    only the classification is needed.
//
//  - GetTypeString() string - returns a formatted string representation of
//    the code type and its associated type string. If the type string is
//    non-empty and not equal (case-insensitive) to the code type's
//    String() method result, the result is formatted as
//    "CodeType: TypeString"; otherwise it is just CodeType.String().
//    This method provides a standardized way to represent parameter
//    configurations in a readable format, suitable for logging, debugging,
//    and user interfaces.
//
//  - SetName(s string) / GetName() string - sets and gets the optional name
//    of the parameter configuration. A parameter may be described by its
//    type only, in which case the name is empty.
//
//  - SetPackage(s string) / GetPackage() string - sets and gets the optional
//    external package name of the parameter configuration. This identifies
//    the package from which the parameter originates.
//
//  - SetSummary(s string) / GetSummary() string - sets and gets the human-
//    readable description of the parameter configuration. The summary
//    provides context about what the parameter represents and its purpose
//    within the system.
//
//  - GetInput() map[int]Params - returns a deep copy of the input parameter
//    map, keyed by integer index. Both the map and each nested Params value
//    are cloned, so the caller may safely modify the returned map and its
//    entries without affecting the internal state. Each Params value in the
//    map represents an input parameter configuration. Nil and empty
//    placeholder entries are skipped and do not appear in the returned map.
//
//  - SetInput(map[int]Params) - replaces the entire input parameter map
//    with a copy of the provided map. The existing input parameters are
//    replaced entirely; nil values in the provided map are copied as-is.
//
//  - UpdInput(i int, p Params) - updates the input parameter configuration
//    at index i. If the input map is empty, it is initialized. If an entry
//    already exists at index i, its value is replaced with the provided
//    parameter configuration. If no entry exists at index i, the map is
//    not modified.
//
//  - DelInput() - removes and releases all input parameters by setting
//    the internal map to nil.
//
//  - GetOutput() map[int]Params - returns a deep copy of the output parameter
//    map, keyed by integer index. Both the map and each nested Params value
//    are cloned, so the caller may safely modify the returned map and its
//    entries without affecting the internal state. Nil and empty placeholder
//    entries are skipped and do not appear in the returned map.
//
//  - SetOutput(map[int]Params) - replaces the entire output parameter map
//    with a copy of the provided map. The existing output parameters are
//    replaced entirely; nil values in the provided map are copied as-is.
//
//  - UpdOutput(i int, p Params) - updates the output parameter configuration
//    at index i. If the output map is empty, it is initialized. If an entry
//    already exists at index i, its value is replaced with the provided
//    parameter configuration. If no entry exists at index i, the map is
//    not modified.
//
//  - DelOutput() - removes and releases all output parameters by setting
//    the internal map to nil.
//
//  - IsEmpty() bool - returns true when the code type is EntryNone, or
//    when the formatted type string (GetTypeString()) has zero length.
//    This can be used to check whether a parameter was properly initialized.
//
//  - IsEqual(Params) bool - compares this instance with another by checking
//    all fields: neither may be empty, the formatted type string must match
//    (compared via String() which delegates to GetTypeString), the summary
//    must match, the name must match, the package must match, and the input
//    and output maps must have identical keys and recursively equal values
//    (compared via IsEqual on each nested element). The map comparison first
//    converts the maps to string-keyed maps via audtls.GetSliceStringer and
//    compares them with maps.Equal, then performs a second pass that compares
//    each nested Params value recursively. Returns false if either
//    configuration is empty or if any field differs.
//
//  - MarshalJSON() ([]byte, error) / UnmarshalJSON([]byte) error - serializes
//    and deserializes to/from JSON format.
//
//  - MarshalCBOR() ([]byte, error) / UnmarshalCBOR([]byte) error - serializes
//    and deserializes to/from CBOR format using the fxamacker/cbor library.
//
//  - MarshalBinary() ([]byte, error) / UnmarshalBinary([]byte) error -
//    implements the encoding.BinaryMarshaler and encoding.BinaryUnmarshaler
//    interfaces; these delegate to the CBOR marshalers, so the binary format
//    is CBOR-encoded data.
//
// # Serialization internals
//
// All serialization formats share a common intermediate representation based
// on the Export struct. When marshaling, the internal fields of the mdl
// instance are mapped onto an Export value via marshallObj, then that value
// is fed to the respective encoder. The marshalers traverse nested Input
// and Output maps recursively, so a full tree is serialized in a single
// call. During marshaling, the internal map keys are sorted to ensure
// deterministic output order.
//
// During deserialization, the raw data is first decoded into an Export
// struct via unmarshallObj. The values are then applied back to the mdl
// fields via unmarshallApply, and nested Input/Output entries are
// reconstructed by creating new mdl instances for each of them. If a nested
// parameter is empty (IsEmpty returns true), nil is stored instead of a
// blank mdl instance.
//
// # Internal implementation
//
// The concrete implementation of the Params interface is the unexported
// type mdl. It holds a sync.RWMutex to protect concurrent access to the
// internal state. The internal fields are:
//
//  - mx: a sync.RWMutex for thread-safe access.
//  - nm: the name of the parameter configuration.
//  - pk: the external package name of the parameter configuration.
//  - tc: the code type (audtps.CodeType) that categorizes the parameter.
//  - ts: the specific type string that provides additional context.
//  - sm: the summary or description of the parameter.
//  - inp: the map of input parameter configurations, keyed by index.
//  - out: the map of output parameter configurations, keyed by index.
//
// # Data flow
//
// The parameter data follows a three-way pipeline across the package:
//
//  +-----------------------------------+                 +------------+
//  |  Source data (API, AST, etc.)    | --(New/Empty)-> |  mdl       |
//  +-----------------------------------+                 +------+-----+
//                                                               |
//                                                               v
//                                               +-----------------------------+
//                                               |  Params interface (public)  |
//                                               +-----------------------------+
//                                                               |
//                  +------------------------+-------------------+
//                  |                        |                   |
//                  v                        v                   v
//           +--------------+       +-----------------+    +-----------+
//           | marshallObj()|       | unmarshallObj() |    | String()  |
//           | -> *Export   |       | -> *Export      |    | -> string |
//           +-------+------+       +---------+-------+    +-----+-----+
//                   |                        |                  |
//                   v                        v                  v
//    +--------------------------+       +---------+       +-----------+
//    | encoder fmt              |       | Export  |       | display   |
//    | (JSON, CBOR, Binary)     |       | -> mdl  |       | / logging |
//    +--------------------------+       +---------+       +-----------+
//                                                               |
//                                                               |
//                                                               |
//                                                               |
//                                                               |
//                              +------------------+-------------+
//                              |                  |
//                              v                  v
//                          +-------+         +--------+
//                          | Bytes |         | Nested |
//                          +-------+         | params |
//                                            +--------+
//                                                |
//                                                v
//                                           +----------+
//                                           | New mdl  |
//                                           | params   |
//                                           +----------+
//
// In short: the public API builds and manipulates mdl objects through
// the Params interface. For serialization, the internal state is mapped
// to an Export intermediary, then encoded via JSON or CBOR. For
// deserialization, the encoded data is decoded into an Export, then
// applied back to a new mdl instance. Nested parameters are handled
// recursively in both directions.

package params

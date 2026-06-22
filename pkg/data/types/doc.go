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

// Package types classifies the code elements handled by the auditor.
//
// A CodeType (uint8) enumerates the kinds of elements an analysis can produce:
// functions, structures, interfaces, primitive types, custom types, constants,
// variables, and dependencies. Each value has a stable textual representation
// used by the serialized formats, and the package provides the helpers needed
// to convert a CodeType to and from that representation.
//
// CodeType.String() returns the upper-case textual representation
// ("FUNCTION", "STRUCT", ...). All serialization formats produce the lower-case
// version ("function", "struct", ...). The parsing of a code type is case
// insensitive and trimming whitespace around the input is handled automatically.
//
// # Enumeration Values
//
// The following constants define the CodeType enumeration. Their numeric value
// follows the declaration order (iota) and is used by the Get helper:
//
// - EntryNone (0): invalid or unspecified code type. This is the zero value
//   of the type and serves as a sentinel for errors or uninitialized state.
//
// - EntryFunction (1): function or method definition, including both standalone
//   functions and methods bound to structs or interfaces.
//
// - EntryStruct (2): struct definition, a composite data type with typed
//   fields that may also carry methods.
//
// - EntryInterface (3): interface definition, a contract specifying method
//   signatures that implementing types must fulfill.
//
// - EntryPrimitive (4): primitive data type such as int, float, string, or
//   bool. These are the basic building blocks of Go's type system.
//
// - EntryCustom (5): custom or user-defined type, including aliases and type
//   definitions that do not fit the other predefined categories.
//
// - EntryConstant (6): constant declaration, a named value bound at compile
//   time. Requires an additional type string to be fully described.
//
// - EntryVariable (7): variable declaration, a named storage location whose
//   value may change at runtime. Requires an additional type string to be
//   fully described.
//
// - EntryDepend (8): placeholder for a dependency element that lives in
//   another package or module. Used when the referenced element has not yet
//   been parsed, keeping references resolvable.
//
// Some code types require an additional type string to be fully described.
// EntryPrimitive, EntryCustom, EntryConstant, EntryVariable, and EntryDepend
// all need a type string. EntryNone also requires a type string so that a
// malformed entry still exposes the information it may hold. EntryFunction,
// EntryStruct, and EntryInterface are self-describing and do not need a type
// string. Use the NeedString helper method to determine this at runtime.
//
// # Public API
//
// Type definition:
//
// - CodeType: the exported type representing a code element category. It is
//   defined as uint8, which keeps it compact in serialized documents and
//   allows storage as a single byte.
//
// Conversion helpers (methods on CodeType):
//
// - CodeType.String() returns the upper-case textual representation of the
//   code type, or an empty string for unknown and out-of-range values.
//   Example: EntryFunction.String() returns "FUNCTION".
//
// - CodeType.Uint8() returns the underlying numeric value of the CodeType.
//   Useful for storage, serialization, or interfaces expecting a number.
//   Example: EntryFunction.Uint8() returns 1.
//
// - CodeType.NeedString() returns true when the code type requires an
//   additional type string to be fully described, false otherwise.
//   EntryFunction, EntryStruct, and EntryInterface return false. All other
//   types, including EntryNone, return true.
//
// Parsing helpers (package-level functions):
//
// - Parse(s string) converts a string descriptor into the corresponding
//   CodeType. The comparison is case insensitive and surrounding whitespace
//   is trimmed. Any combination of upper and lower case letters is accepted
//   (for example "function", "FUNCTION", "FuNcTiOn"). Returns EntryNone for
//   unrecognized input.
//
// - Get(i uint8) converts a numeric index to the corresponding CodeType. If
//   the index does not match a known value, EntryNone is returned instead of
//   an invalid enumeration value. Only the ordinal positions corresponding
//   to EntryFunction through EntryDepend are accepted; any other value
//   returns EntryNone.
//
// List helpers (package-level functions):
//
// - EntryTypeList() returns a slice of the string representations of the
//   analyzable code types. Includes the seven real code element types but
//   excludes EntryDepend (a placeholder, not an analyzable element) and
//   EntryNone (invalid). Order follows the enumeration declarations. The
//   returned strings are the upper-case names from the String method.
//   Example output: ["FUNCTION", "STRUCT", "INTERFACE", "PRIMITIVE",
//   "CUSTOM", "CONSTANT", "VARIABLE"].
//
// - List() returns a slice of the CodeType values for the analyzable code
//   types. Same composition and order as EntryTypeList, but in numeric form.
//   Example output: [1, 2, 3, 4, 5, 6, 7].
//
// # Serialization
//
// A code type is serialized as its lower-case textual representation and can be
// read back either from that representation or from its numeric value. The
// package implements the following marshaling and unmarshaling interfaces:
//
// - JSON (MarshalJSON / UnmarshalJSON): implements json.Marshaler and
//   json.Unmarshaler. The code type is serialized as a JSON string containing
//   the lower-case textual representation (for example "function" or
//   "constant"). EntryNone is serialized as the audpkg.Unknown marker
//   (defined in github.com/nabbar/auditor/pkg/generic) as a JSON string.
//   On deserialization, the payload is first decoded as a JSON string and
//   parsed with Parse. If decoding as a string fails, the payload is decoded
//   as a JSON number (uint8) and converted with Get, so both textual and
//   numeric forms are accepted. If the resolved value is still EntryNone, the
//   marshallEmpty helper is called to check for empty or unknown markers.
//   If none of the approaches resolve the value, an error is returned.
//
// - CBOR (MarshalCBOR / UnmarshalCBOR): implements CBOR marshaling using the
//   fxamacker/cbor/v2 library. The code type is serialized as a CBOR string
//   containing the lower-case textual representation. EntryNone is serialized
//   as the audpkg.Unknown marker. The same two-step deserialization strategy
//   applies: string first, then uint8, then marshallEmpty fallback.
//
// - Binary (MarshalBinary / UnmarshalBinary): implements
//   encoding.BinaryMarshaler / encoding.BinaryUnmarshaler by delegating
//   entirely to MarshalCBOR / UnmarshalCBOR. CBOR is the canonical binary
//   format for CodeType.
//
// - Text (MarshalText / UnmarshalText): implements encoding.TextMarshaler
//   and encoding.TextUnmarshaler, providing a simple string-based interchange
//   format. MarshalText uses the same lower-case textual representation as the
//   other formats, but for unknown types (EntryNone) it returns the empty
//   string rather than the "unknown" marker used by JSON and CBOR. This is
//   because EntryNone.String() returns an empty string, and the TextMarshaler
//   contract does not include the audpkg.Unknown marker. UnmarshalText parses
//   with Parse and falls back to marshallEmpty for unknown values; whitespace
//   is trimmed and surrounding quotation marks are stripped.
//
// Internal helper:
//
// - marshallEmpty validates a raw string value and returns either EntryNone
//   or an error. It trims whitespace, strips surrounding double or single
//   quotation marks, and checks whether the resulting string is empty or
//   matches the audpkg.Unknown marker (case-insensitive). In either case,
//   the receiver is set to EntryNone and nil is returned. If the string does
//   not match either condition, an error describing the raw value is returned.
//   This helper is used by the unmarshaling methods as a final fallback.
//
// # Usage Examples
//
// Creating and converting a CodeType:
//
//   var ct types.CodeType = types.EntryFunction
//   fmt.Println(ct.String()) // "FUNCTION"
//   fmt.Println(ct.Uint8())  // 1
//   fmt.Println(ct.NeedString()) // false
//
// Parsing from a string:
//
//   ct := types.Parse("function")    // EntryFunction
//   ct := types.Parse("  Struct  ") // EntryStruct
//   ct := types.Parse("FuNcTiOn")   // EntryFunction
//   ct := types.Parse("unknown")     // EntryNone
//
// Parsing from a numeric index:
//
//   ct := types.Get(1) // EntryFunction
//   ct := types.Get(9) // EntryNone (out of range)
//
// Getting the list of analyzable types:
//
//   strings := types.EntryTypeList() // ["FUNCTION", "STRUCT", ...]
//   types := types.List()            // [1, 2, 3, 4, 5, 6, 7]
//
// Serializing to JSON:
//
//   data, err := json.Marshal(types.EntryFunction)
//   // data contains: []byte(`"function"`)
//
//   var ct types.CodeType
//   err = json.Unmarshal([]byte(`"function"`), &ct)
//   // ct is EntryFunction
//
//   // Numeric form is also accepted:
//   err = json.Unmarshal([]byte(`1`), &ct)
//   // ct is EntryFunction
//
// # Data Flow
//
// A CodeType flows through the auditor in three stages:
//
// 1. Creation and classification: the analysis phase discovers code elements
//    and assigns each one a CodeType value. The classification is driven by
//    the AST node encountered: function declarations map to EntryFunction,
//    struct type declarations to EntryStruct, and so on.
//
// 2. Processing and filtering: the code types are used to filter and group
//    elements during the analysis pipeline. The List and EntryTypeList
//    helpers provide the full set of analyzable types. NeedString tells
//    downstream consumers whether they must also store a type string for a
//    given CodeType.
//
// 3. Serialization and persistence: the code types are serialized into
//    JSON, CBOR, Text or binary format for reporting, storage, or
//    inter-process communication. Deserialization on the consumer side
//    accepts both the lower-case textual form and the numeric form, providing
//    backward compatibility across auditor versions.
//
// The flow can be visualized as:
//
//   AST Analysis -> CodeType assignment -> Filter/Group -> Serialization
//
//   Parse(string) or Get(uint8) -> CodeType -> String() or Uint8()
//
//   CodeType -> (Marshal) -> []byte -> (Unmarshal) -> CodeType

package types

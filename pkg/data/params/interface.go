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

package params

import (
	"encoding"
	"encoding/json"
	"fmt"

	"github.com/fxamacker/cbor/v2"
	audtps "github.com/nabbar/auditor/pkg/data/types"
)

// FuncParams represents a function type that creates and returns a new
// Params instance.
//
// This function type is typically used as a factory, to create the instances
// of the Params interface. It allows a flexible instantiation of the
// parameter configurations without a direct dependency on the concrete
// implementation, and it gives the collections the ability to build a
// missing element on demand.
//
// A FuncParams value is invoked without any argument and yields a fully
// initialized Params.
type FuncParams func() Params

// Params represents an interface for handling the parameter configurations.
//
// The Params interface provides a comprehensive set of methods for managing
// the parameter configuration data, including the serialization and the
// deserialization capabilities, the code type information and the summary
// descriptions. It implements multiple standard Go interfaces to support the
// various data formats and the string representations.
//
// This interface enables a consistent handling of the parameter
// configurations across the different parts of the application, while keeping
// the flexibility of the implementation.
type Params interface {
	// Serialization and deserialization interfaces.
	json.Marshaler
	json.Unmarshaler
	cbor.Marshaler
	cbor.Unmarshaler
	encoding.BinaryMarshaler
	encoding.BinaryUnmarshaler

	// Stringer interface implementation for string representation.
	fmt.Stringer

	// IsEmpty checks whether this parameter configuration carries no usable
	// type information.
	//
	// A configuration is considered empty when the code type is EntryNone or
	// when the formatted type string representation is empty. An empty
	// configuration is not considered a valid parameter and cannot be used
	// for meaningful comparisons or serialization.
	//
	// Returns:
	//   - bool: true if the configuration is empty, false otherwise.
	IsEmpty() bool

	// IsEqual compares this parameter configuration with another one for
	// structural equality.
	//
	// Two configurations are equal when neither is empty and all fields match:
	// the type code, the type string (compared via the formatted type string
	// representation), the summary, the name, the package, and the input and
	// output maps. For the maps, both the keys and the values are compared
	// recursively by calling IsEqual on each nested element.
	//
	// Parameters:
	//   - f: The Params instance to compare against.
	//
	// Returns:
	//   - bool: true if both configurations are structurally identical, false
	//     otherwise.
	IsEqual(f Params) bool

	// Clone creates and returns a deep copy of this parameter configuration.
	//
	// The returned copy has its own independent internal state, including
	// cloned input and output parameter maps. Modifying the clone will not
	// affect the original configuration.
	//
	// Returns:
	//   - Params: A deep copy of this parameter configuration.
	Clone() Params

	// GetType retrieves the code type and its associated type string.
	//
	// Returns:
	//   - audtps.CodeType: The code type representing the category or
	//     classification of the parameter configuration.
	//   - string: The type string providing additional contextual information
	//     about the type.
	GetType() (audtps.CodeType, string)

	// GetTypeString generates a formatted string representation of the code
	// type and of its associated type string.
	//
	// If the type string is non-empty and not equal (case-insensitive) to the
	// code type name, the result is formatted as
	// "CodeType: TypeString", otherwise it is just the CodeType.String()
	// representation. This method provides a standardized way to represent the
	// parameter configurations in a readable format.
	//
	// Returns:
	//   - string: The formatted string representation of the code type and of
	//     the type string.
	GetTypeString() string

	// GetTypeCode retrieves the code type of this parameter configuration.
	//
	// Returns:
	//   - audtps.CodeType: The code type representing the category or
	//     classification of the parameter configuration.
	GetTypeCode() audtps.CodeType

	// SetName sets the name of this parameter configuration.
	//
	// Parameters:
	//   - s: The name string to assign to this parameter configuration.
	SetName(s string)

	// GetName retrieves the name of this parameter configuration.
	//
	// Returns:
	//   - string: The current name of the parameter configuration.
	GetName() string

	// SetPackage sets the package name of this parameter configuration.
	//
	// Parameters:
	//   - s: The package name to assign to this parameter configuration.
	SetPackage(s string)

	// GetPackage retrieves the package name of this parameter configuration.
	//
	// Returns:
	//   - string: The current package name of the parameter configuration.
	GetPackage() string

	// SetSummary updates the summary description of this parameter
	// configuration.
	//
	// The summary provides a concise description of what the parameter
	// configuration represents and of its purpose within the system. It is
	// useful for the documentation, for the user interfaces and for the
	// debugging purposes.
	//
	// Parameters:
	//   - s: The summary description string to assign.
	SetSummary(s string)

	// GetSummary retrieves the summary description of this parameter
	// configuration.
	//
	// Returns:
	//   - string: The current summary string that describes the parameter
	//     configuration.
	GetSummary() string

	// GetInput retrieves the map of the input parameter configurations keyed
	// by index.
	//
	// The returned map is a copy of the internal one, so that the caller
	// cannot alter the state of the configuration by modifying it.
	//
	// Returns:
	//   - map[int]Params: A map of Params instances keyed by their index,
	//     representing the input parameters.
	GetInput() map[int]Params

	// SetInput replaces the map of the input parameter configurations with
	// the provided one.
	//
	// The existing input parameters are replaced entirely; the provided map
	// is copied into the internal storage.
	//
	// Parameters:
	//   - map[int]Params: A map of Params instances keyed by index to set as
	//     the input parameters.
	SetInput(map[int]Params)

	// UpdInput updates the input parameter configuration at the specified index
	// with the provided Params value.
	//
	// Parameters:
	//   - int: The index of the input parameter to update.
	//   - Params: The Params instance to set at the given index.
	UpdInput(int, Params)

	// DelInput removes all the input parameter configurations.
	//
	// The internal map is cleared and released, so the configuration does
	// not hold any reference to the removed parameters anymore.
	DelInput()

	// GetOutput retrieves the map of the output parameter configurations keyed
	// by index.
	//
	// The returned map is a copy of the internal one, so that the caller
	// cannot alter the state of the configuration by modifying it.
	//
	// Returns:
	//   - map[int]Params: A map of Params instances keyed by their index,
	//     representing the output parameters.
	GetOutput() map[int]Params

	// SetOutput replaces the map of the output parameter configurations with
	// the provided one.
	//
	// The existing output parameters are replaced entirely; the provided map
	// is copied into the internal storage.
	//
	// Parameters:
	//   - map[int]Params: A map of Params instances keyed by index to set as
	//     the output parameters.
	SetOutput(map[int]Params)

	// UpdOutput updates the output parameter configuration at the specified
	// index with the provided Params value.
	//
	// Parameters:
	//   - int: The index of the output parameter to update.
	//   - Params: The Params instance to set at the given index.
	UpdOutput(int, Params)

	// DelOutput removes all the output parameter configurations.
	//
	// The internal map is cleared and released, so the configuration does
	// not hold any reference to the removed parameters anymore.
	DelOutput()
}

// New creates and returns a new Params instance with the specified type
// string and code type.
//
// This constructor function initializes a new parameter configuration with
// the given type string and code type. The summary is initialized as an empty
// string, allowing for a later population of the descriptive information.
//
// Parameters:
//   - srcType: The type string that qualifies the parameter configuration.
//   - srcCode: An audtps.CodeType value that categorizes the parameter
//     configuration.
//
// Returns:
//   - Params: A new instance implementing the Params interface, with the name
//     and the summary initialized to empty strings, and the input and output
//     maps initialized to nil.
func New(srcType string, srcCode audtps.CodeType) Params {
	return &mdl{
		nm:  "",
		tc:  srcCode,
		ts:  srcType,
		sm:  "",
		inp: nil,
		out: nil,
	}
}

// Empty creates and returns a new Params instance with the default and empty
// values.
//
// This constructor function initializes a new parameter configuration with all
// the fields set to their zero or empty values. The code type is set to
// audtps.EntryNone, indicating that no specific entry type is known. The
// name, the type string and the summary are empty strings, and the input and
// the output maps are nil.
//
// It is the counterpart of the New constructor, without any code type, and it
// is used by the deserializers to build the objects they decode into.
//
// Returns:
//   - Params: A new instance implementing the Params interface, with all the
//     fields initialized to their empty or zero values.
func Empty() Params {
	return &mdl{
		nm:  "",
		tc:  audtps.EntryNone,
		ts:  "",
		sm:  "",
		inp: nil,
		out: nil,
	}
}

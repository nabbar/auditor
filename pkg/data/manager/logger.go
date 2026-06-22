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

package manager

import liblog "github.com/nabbar/golib/logger"

// Info logs an informational message.
//
// This method delegates to the embedded UI manager's Info method, so that the
// message is rendered by the same channel as the rest of the messages of the
// application.
//
// Parameters:
//   - format: A format string for the log message, following standard Go fmt conventions
//   - args: Variable arguments to be formatted into the log message
func (o *mdl) Info(format string, args ...any) {
	o.sem.Info(format, args...)
}

// InfoData logs an informational message with an associated data.
//
// This method delegates to the InfoData method of the embedded user interface
// manager, so that the structured data is rendered by the same channel as the
// rest of the messages of the application.
//
// Parameters:
//   - format: A format string for the log message, following the standard Go
//     fmt conventions.
//   - data: The data to attach to the message.
//   - args: The variable arguments to be formatted into the log message.
func (o *mdl) InfoData(format string, data any, args ...any) {
	o.sem.InfoData(format, data, args...)
}

// Warning logs a warning message.
//
// This method delegates to the embedded UI manager's Warning method, so that the
// message is rendered by the same channel as the rest of the messages of the
// application.
//
// Parameters:
//   - format: A format string for the log message, following standard Go fmt conventions
//   - args: Variable arguments to be formatted into the log message
func (o *mdl) Warning(format string, args ...any) {
	o.sem.Warning(format, args...)
}

// WarningData logs a warning message with an associated data.
//
// This method delegates to the WarningData method of the embedded user
// interface manager, so that the structured data is rendered by the same
// channel as the rest of the messages of the application.
//
// Parameters:
//   - format: A format string for the log message, following the standard Go
//     fmt conventions.
//   - data: The data to attach to the message.
//   - args: The variable arguments to be formatted into the log message.
func (o *mdl) WarningData(format string, data any, args ...any) {
	o.sem.WarningData(format, data, args...)
}

// Error logs an error message.
//
// This method delegates to the embedded UI manager's Error method, so that the
// message is rendered by the same channel as the rest of the messages of the
// application.
//
// Parameters:
//   - format: A format string for the log message, following standard Go fmt conventions
//   - args: Variable arguments to be formatted into the log message
func (o *mdl) Error(format string, args ...any) {
	o.sem.Error(format, args...)
}

// ErrorData logs an error message with an associated data.
//
// This method delegates to the ErrorData method of the embedded user interface
// manager, so that the structured data is rendered by the same channel as the
// rest of the messages of the application.
//
// Parameters:
//   - format: A format string for the log message, following the standard Go
//     fmt conventions.
//   - data: The data to attach to the message.
//   - args: The variable arguments to be formatted into the log message.
func (o *mdl) ErrorData(format string, data any, args ...any) {
	o.sem.ErrorData(format, data, args...)
}

// ErrorStack logs an error with the stack trace information.
//
// This method delegates to the ErrorStack method of the embedded user
// interface manager, so that the error message and the stack trace are
// rendered by the same channel as the rest of the messages of the application.
//
// Parameters:
//   - message: The error message to log, that describes the nature of the
//     error.
//   - errs: One or more error instances to include in the log, that provide
//     the additional context.
func (o *mdl) ErrorStack(message string, errs ...error) {
	o.sem.ErrorStack(message, errs...)
}

// ErrorStackData logs an error with the stack trace information and an
// associated data.
//
// This method delegates to the ErrorStackData method of the embedded user
// interface manager, so that the structured data is rendered by the same
// channel as the rest of the messages of the application.
//
// Parameters:
//   - message: The error message to log, that describes the nature of the
//     error.
//   - data: The data to attach to the message.
//   - errs: One or more error instances to include in the log, that provide
//     the additional context.
func (o *mdl) ErrorStackData(message string, data any, errs ...error) {
	o.sem.ErrorStackData(message, data, errs...)
}

// Fatal logs a fatal error message and terminates the process.
//
// This method delegates to the embedded UI manager's Fatal method, so that the
// message is rendered by the same channel as the rest of the messages of the
// application. Fatal errors indicate issues that make continued execution
// impossible or unsafe.
//
// Parameters:
//   - format: A format string for the log message, following standard Go fmt conventions
//   - args: Variable arguments to be formatted into the log message
func (o *mdl) Fatal(format string, args ...any) {
	o.sem.Fatal(format, args...)
}

// FatalStack logs a fatal error with the stack trace information and
// terminates the process.
//
// This method delegates to the FatalStack method of the embedded user
// interface manager, so that the fatal error message and the stack trace are
// rendered by the same channel as the rest of the messages of the application.
//
// Parameters:
//   - message: The fatal error message to log, that describes the nature of
//     the critical failure.
//   - errs: One or more error instances to include in the log, that provide
//     the additional context.
func (o *mdl) FatalStack(message string, errs ...error) {
	o.sem.FatalStack(message, errs...)
}

// Logger returns the logger of the embedded user interface manager.
//
// The manager therefore logs through the same channel as the rest of the
// application, which keeps the messages of the analysis and the messages of
// the user interface consistent.
//
// Returns:
//   - liblog.Logger: The logger of the user interface manager.
func (o *mdl) Logger() liblog.Logger {
	return o.sem.Logger()
}

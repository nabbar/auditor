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

package llm

import "os"

func (o *mdl) savePrompt(sv *os.File, prt []byte) error {
	if sv == nil || len(prt) == 0 {
		return nil
	}

	_, err := sv.WriteString("\n=================== PROMPT ===================\n")
	if err != nil {
		o.uim.ErrorStack("cannot write to file "+sv.Name(), err)
	}

	_, err = sv.Write(prt)
	if err != nil {
		o.uim.ErrorStack("cannot write to file "+sv.Name(), err)
	}

	_, err = sv.WriteString("\n==============================================\n")
	if err != nil {
		o.uim.ErrorStack("cannot write to file "+sv.Name(), err)
	}

	return sv.Sync()
}

func (o *mdl) saveResponse(sv *os.File, rsp []byte) error {
	if sv == nil || len(rsp) == 0 {
		return nil
	}

	_, err := sv.WriteString("\n=================== RESPONSE ===================\n")
	if err != nil {
		o.uim.ErrorStack("cannot write to file "+sv.Name(), err)
	}

	_, err = sv.Write(rsp)
	if err != nil {
		o.uim.ErrorStack("cannot write to file "+sv.Name(), err)
	}

	_, err = sv.WriteString("\n==============================================\n")
	if err != nil {
		o.uim.ErrorStack("cannot write to file "+sv.Name(), err)
	}

	return sv.Sync()
}

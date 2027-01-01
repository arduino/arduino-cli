// This file is part of arduino-cli.
//
// Copyright 2020 ARDUINO SA (http://www.arduino.cc/)
//
// This software is released under the GNU General Public License version 3,
// which covers the main part of arduino-cli.
// The terms of this license can be found at:
// https://www.gnu.org/licenses/gpl-3.0.en.html
//
// You can be released from the requirements of the above licenses by purchasing
// a commercial license. Buying such a license is mandatory if you want to
// modify or otherwise use the software for commercial activities involving the
// Arduino software without disclosing the source code of your own applications.
// To purchase a commercial license, send an email to license@arduino.cc.

package ctags

import (
	"bufio"
	"os"
	"slices"
	"strings"
)

func (p *Parser) fixCLinkageTagsDeclarations() {
	linesMap := p.FindCLinkageLines(p.tags)
	for i := range p.tags {
		if slices.Contains(linesMap[p.tags[i].Filename], p.tags[i].Line) &&
			!strings.Contains(p.tags[i].PrototypeModifiers, keywordExternC) {
			p.tags[i].PrototypeModifiers = p.tags[i].PrototypeModifiers + " " + keywordExternC
		}
	}
}

func (p *Parser) prototypeAndCodeDontMatch(tag *Tag) bool {
	if tag.SkipMe {
		return true
	}

	code := removeGNUAttributes(removeSpacesAndTabs(tag.Code))

	if !strings.Contains(code, ")") {
		// Add to code non-whitespace non-comments tokens until we find a closing round bracket
		file, err := os.Open(tag.Filename)
		if err == nil {
			defer file.Close()

			scanner := bufio.NewScanner(file)
			line := 1

			// skip lines until we get to the start of this tag
			for scanner.Scan() && line < tag.Line {
				line++
			}

			// read up to 10 lines in search of a closing paren
			multilinecomment := false
			temp := ""

			code, multilinecomment = removeComments(scanner.Text(), multilinecomment)
			for scanner.Scan() && line < (tag.Line+10) && !strings.Contains(temp, ")") {
				temp, multilinecomment = removeComments(scanner.Text(), multilinecomment)
				code += temp
			}
		}
	}

	// GNU function attributes (e.g. "__attribute__((always_inline))") may be
	// placed between the return type and the function name, so ignore them
	// when matching the code against the prototype.
	code = removeGNUAttributes(removeSpacesAndTabs(code))

	prototype := removeSpacesAndTabs(tag.Prototype)
	prototype = removeTralingSemicolon(prototype)

	// Prototype matches exactly with the code?
	ret := strings.Index(code, prototype)

	if ret == -1 {
		// If the definition is multiline ctags uses the function name as line number
		// Try to match functions in the form
		// void
		// foo() {}

		// Add to code n non-whitespace non-comments tokens before the code line

		code = removeEverythingAfterClosingRoundBracket(code)
		// Get how many characters are "missing"
		n := strings.Index(prototype, code)
		line := 0
		// Add these characters to "code" string
		code, line = getFunctionProtoWithNPreviousCharacters(tag, code, n)
		code = removeGNUAttributes(code)
		// Check again for perfect matching
		ret = strings.Index(code, prototype)
		if ret != -1 {
			tag.Line = line
		}
	}

	return ret == -1
}

// removeGNUAttributes removes GNU-style function attributes (for example
// "__attribute__((always_inline))") from code, including attributes with
// nested parentheses in their arguments. Unbalanced attribute parentheses are
// left untouched.
func removeGNUAttributes(code string) string {
	const attributeKeyword = "__attribute__"
	for {
		startIdx := strings.Index(code, attributeKeyword)
		if startIdx == -1 {
			return code
		}
		openIdx := startIdx + len(attributeKeyword)
		if openIdx >= len(code) || code[openIdx] != '(' {
			return code
		}
		depth := 0
		closeIdx := -1
		for i := openIdx; i < len(code); i++ {
			switch code[i] {
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 {
					closeIdx = i + 1
				}
			}
			if closeIdx != -1 {
				break
			}
		}
		if closeIdx == -1 {
			// Unbalanced parentheses: leave the code unchanged.
			return code
		}
		code = code[:startIdx] + code[closeIdx:]
	}
}

func findTemplateMultiline(tag *Tag) string {
	code, _ := getFunctionProtoUntilTemplateToken(tag, tag.Code)
	return removeEverythingAfterClosingRoundBracket(code)
}

func removeEverythingAfterClosingRoundBracket(s string) string {
	n := strings.Index(s, ")")
	return s[0 : n+1]
}

func getFunctionProtoUntilTemplateToken(tag *Tag, code string) (string, int) {

	/* FIXME I'm ugly */
	line := 0

	file, err := os.Open(tag.Filename)
	if err == nil {
		defer file.Close()

		scanner := bufio.NewScanner(file)
		multilinecomment := false
		var textBuffer []string

		// buffer lines until we get to the start of this tag
		for scanner.Scan() && line < (tag.Line-1) {
			line++
			text := scanner.Text()
			textBuffer = append(textBuffer, text)
		}

		for line > 0 && !strings.Contains(code, keywordTemplate) {

			line = line - 1
			text := textBuffer[line]

			text, multilinecomment = removeComments(text, multilinecomment)

			code = text + code
		}
	}
	return code, line
}

func getFunctionProtoWithNPreviousCharacters(tag *Tag, code string, n int) (string, int) {

	/* FIXME I'm ugly */
	expectedPrototypeLen := len(code) + n
	line := 0

	file, err := os.Open(tag.Filename)
	if err == nil {
		defer file.Close()

		scanner := bufio.NewScanner(file)
		multilinecomment := false
		var textBuffer []string

		// buffer lines until we get to the start of this tag
		for scanner.Scan() && line < (tag.Line-1) {
			line++
			text := scanner.Text()
			textBuffer = append(textBuffer, text)
		}

		for line > 0 && len(code) < expectedPrototypeLen {

			line = line - 1
			text := textBuffer[line]

			text, multilinecomment = removeComments(text, multilinecomment)

			code = text + code
			code = removeSpacesAndTabs(code)
		}
	}
	return code, line
}

func removeComments(text string, multilinecomment bool) (string, bool) {
	// Remove C++ style comments
	if strings.Contains(text, "//") {
		text = text[0:strings.Index(text, "//")]
	}

	// Remove C style comments
	if strings.Contains(text, "*/") {
		if strings.Contains(text, "/*") {
			// C style comments on the same line
			text = text[0:strings.Index(text, "/*")] + text[strings.Index(text, "*/")+1:len(text)-1]
		} else {
			text = text[strings.Index(text, "*/")+1 : len(text)-1]
			multilinecomment = true
		}
	}

	if multilinecomment {
		if strings.Contains(text, "/*") {
			text = text[0:strings.Index(text, "/*")]
			multilinecomment = false
		} else {
			text = ""
		}
	}
	return text, multilinecomment
}

// FindCLinkageLines scans the source files searching for "extern C" context
// It save the line numbers in a map filename -> {lines...}
func (p *Parser) FindCLinkageLines(tags []*Tag) map[string][]int {
	lines := make(map[string][]int)

	for _, tag := range tags {
		if lines[tag.Filename] != nil {
			break
		}

		file, err := os.Open(tag.Filename)
		if err != nil {
			continue
		}
		lines[tag.Filename] = append(lines[tag.Filename], -1)

		scanner := bufio.NewScanner(file)

		// we can't remove the comments otherwise the line number will be wrong
		// there are three cases:
		// 1 - extern "C" void foo()
		// 2 - extern "C" {
		//		void foo();
		//		void bar();
		//	}
		// 3 - extern "C"
		//	{
		//		void foo();
		//		void bar();
		//	}
		// case 1 and 2 can be simply recognized with string matching and indent level count
		// case 3 needs specia attention: if the line ONLY contains `extern "C"` string, don't bail out on indent level = 0

		inScope := false
		enteringScope := false
		indentLevels := 0
		line := 0

		externCDecl := removeSpacesAndTabs(keywordExternC)

		for scanner.Scan() {
			line++
			str := removeSpacesAndTabs(scanner.Text())

			if len(str) == 0 {
				continue
			}

			// check if we are on the first non empty line after externCDecl in case 3
			if enteringScope {
				enteringScope = false
			}

			// check if the line contains externCDecl
			if strings.Contains(str, externCDecl) {
				inScope = true
				if len(str) == len(externCDecl) {
					// case 3
					enteringScope = true
				}
			}
			if inScope {
				lines[tag.Filename] = append(lines[tag.Filename], line)
			}
			indentLevels += strings.Count(str, "{") - strings.Count(str, "}")

			// Bail out if indentLevel is zero and we are not in case 3
			if indentLevels == 0 && !enteringScope {
				inScope = false
			}
		}

		file.Close()
	}
	return lines
}

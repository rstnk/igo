// Package merge combines several gitignore templates into one file.
//
// Templates are emitted in the order the user asked for them, each under a
// header naming its source. Only consecutive identical patterns are dropped:
// intervening rules may change Git's last-matching-pattern semantics.
package merge

import (
	"strings"
)

// headerWidth is how wide a block header's dash fill stretches, e.g.
// "# Go ---------------------------------------------------------------".
const headerWidth = 70

// Block is one named template to include in the output.
type Block struct {
	// Name identifies the source in the emitted header, e.g. "Go".
	Name string
	// Content is the raw template text.
	Content string
}

// Merge renders blocks into a single .gitignore. The result always ends
// with exactly one newline.
func Merge(blocks []Block) string {
	var out strings.Builder

	var previous pattern
	for i, block := range blocks {
		body := dedupe(block.Content, &previous)
		if i > 0 {
			out.WriteString("\n")
		}
		writeHeader(&out, block.Name)
		out.WriteString("\n")
		if body == "" {
			// The header stays so the file still reflects what was asked
			// for, but a bare one would look like a mistake.
			body = "# (every pattern is already covered above)"
		}
		out.WriteString(body)
		out.WriteString("\n")
	}
	return out.String()
}

// writeHeader writes a block header naming its source, padded with dashes
// out to headerWidth. Names too long to leave room for at least a couple
// of dashes just get those, rather than a truncated or negative fill.
func writeHeader(out *strings.Builder, name string) {
	out.WriteString("# ")
	out.WriteString(name)
	out.WriteString(" ")

	const minDashes = 2
	dashes := headerWidth - len("# ") - len(name) - len(" ")
	out.WriteString(strings.Repeat("-", max(dashes, minDashes)))
}

// paragraph is a run of non-blank lines plus the blank lines that preceded
// it, which is how blank-line structure survives the rewrite.
type paragraph struct {
	lead  int
	lines []string
}

// pattern tracks the last effective rule, across blocks and comments.
type pattern struct {
	line  string
	valid bool
}

// dedupe drops only consecutive byte-identical rules. The last matching
// rule wins in Git, so a duplicate separated by another rule must survive.
func dedupe(content string, previous *pattern) string {
	var kept []paragraph
	for _, para := range paragraphs(content) {
		var lines []string
		patterns, survivors := 0, 0
		for _, line := range para.lines {
			if isComment(line) {
				lines = append(lines, line)
				continue
			}
			patterns++
			if previous.valid && previous.line == line {
				continue
			}
			*previous = pattern{line: line, valid: true}
			survivors++
			lines = append(lines, line)
		}
		// A paragraph that was all comments is a standalone note and stays.
		// One that had patterns is only worth keeping if some survived.
		if patterns > 0 && survivors == 0 {
			continue
		}
		kept = append(kept, paragraph{lead: para.lead, lines: lines})
	}

	var out strings.Builder
	for i, para := range kept {
		if i > 0 {
			// One newline ends the previous paragraph, the rest are the
			// blank lines that separated the two in the source.
			out.WriteString(strings.Repeat("\n", max(para.lead, 1)+1))
		}
		out.WriteString(strings.Join(para.lines, "\n"))
	}
	return out.String()
}

// paragraphs splits content on blank lines, remembering how many blank
// lines preceded each one.
func paragraphs(content string) []paragraph {
	var paras []paragraph
	current := -1
	blanks := 0

	for line := range strings.Lines(content) {
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			blanks++
			current = -1
			continue
		}
		if current < 0 {
			paras = append(paras, paragraph{lead: blanks})
			current = len(paras) - 1
			blanks = 0
		}
		paras[current].lines = append(paras[current].lines, line)
	}
	return paras
}

func isComment(line string) bool {
	return strings.HasPrefix(line, "#")
}

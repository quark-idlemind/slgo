package main

// man --brief: a page cut down to what a reader who already knows how
// to use a shell needs, worked out from the page rather than written
// beside it, so that it cannot say something the page no longer does.
//
// What is kept: every heading, the first sentence of every paragraph
// and list item, and every example and table whole.  A page leads each
// paragraph with its claim and follows it with the reasoning, so the
// first sentence is the claim.
// Why: doc/slsh.md#the-brief-form-for-an-agent

import (
	"regexp"
	"strings"
)

// sentenceEnd is a full stop, with any closing quote, bracket or
// backtick, followed by the two spaces the house style puts after one.
var sentenceEnd = regexp.MustCompile("[.!?][\"')`*_]*  ")

// manBrief is the markdown of a page cut down for --brief.
func manBrief(src string) string {
	lines := strings.Split(src, "\n")
	var out []string
	for i := 0; i < len(lines); {
		line := lines[i]
		switch {
		case isBlankLine(line):
			out = append(out, "")
			i++
		case strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t"):
			// An example, kept as it stands, blank lines inside it too.
			j := i
			for j < len(lines) && (isBlankLine(lines[j]) || strings.HasPrefix(lines[j], "    ") || strings.HasPrefix(lines[j], "\t")) {
				j++
			}
			for j > i && isBlankLine(lines[j-1]) {
				j--
			}
			out = append(out, lines[i:j]...)
			i = j
		case strings.HasPrefix(line, "```"):
			j := i + 1
			for j < len(lines) && !strings.HasPrefix(lines[j], "```") {
				j++
			}
			if j < len(lines) {
				j++
			}
			out = append(out, lines[i:j]...)
			i = j
		case strings.HasPrefix(line, "#"), strings.HasPrefix(line, "|"):
			out = append(out, line)
			i++
		default:
			// A paragraph or a list item: its lines up to a blank, a
			// heading, an example, or the next item.
			marker := listMarker(line)
			j := i + 1
			for j < len(lines) && !isBlankLine(lines[j]) &&
				!strings.HasPrefix(lines[j], "#") && !strings.HasPrefix(lines[j], "|") &&
				!(strings.HasPrefix(lines[j], "    ") && marker == "") &&
				listMarker(lines[j]) == "" {
				j++
			}
			text := joinLines(lines[i:j])
			if marker != "" {
				text = marker + firstSentence(strings.TrimPrefix(text, marker))
			} else {
				text = firstSentence(text)
			}
			out = append(out, text)
			i = j
		}
	}
	return squeezeBlank(strings.Join(out, "\n"))
}

func isBlankLine(s string) bool { return strings.TrimSpace(s) == "" }

// listMarker is the "- " or "1. " a list item starts with, or "".
func listMarker(line string) string {
	if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") {
		return line[:2]
	}
	n := 0
	for n < len(line) && line[n] >= '0' && line[n] <= '9' {
		n++
	}
	if n > 0 && strings.HasPrefix(line[n:], ". ") {
		return line[:n+2]
	}
	return ""
}

// joinLines makes one line of a paragraph, two spaces after a line that
// ends a sentence and one otherwise, as package md joins them.
func joinLines(lines []string) string {
	var b strings.Builder
	for i, l := range lines {
		l = strings.TrimSpace(l)
		if i > 0 {
			prev := strings.TrimSpace(lines[i-1])
			if prev != "" && strings.ContainsRune(".!?", rune(prev[len(prev)-1])) {
				b.WriteString("  ")
			} else {
				b.WriteString(" ")
			}
		}
		b.WriteString(l)
	}
	return b.String()
}

func firstSentence(s string) string {
	if loc := sentenceEnd.FindStringIndex(s); loc != nil {
		return s[:loc[1]-2]
	}
	return s
}

// squeezeBlank leaves at most one blank line between blocks.
func squeezeBlank(s string) string {
	for strings.Contains(s, "\n\n\n") {
		s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	}
	return strings.TrimSpace(s) + "\n"
}

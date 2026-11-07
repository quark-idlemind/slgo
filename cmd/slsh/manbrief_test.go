package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// TestABriefKeepsHeadingsFirstSentencesAndExamples.
func TestABriefKeepsHeadingsFirstSentencesAndExamples(t *testing.T) {
	src := "Opening claim here.  The reasoning\nthat follows it.\n\n" +
		"    example one\n\n    example two\n\n" +
		"## A section\n\n" +
		"Claim across a\nline break.\nReasoning after the break.\n\n" +
		"- first item.  Its reasoning.\n- second item\n\n" +
		"| a | b |\n| --- | --- |\n| 1 | 2 |\n\n" +
		"Ends with a quote \"like this.\"  And more.\n"
	got := manBrief(src)
	for _, want := range []string{
		"Opening claim here.\n",
		"    example one\n\n    example two\n",
		"## A section\n",
		"Claim across a line break.\n",
		"- first item.\n- second item\n",
		"| 1 | 2 |\n",
		"Ends with a quote \"like this.\"\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("brief should contain %q:\n%s", want, got)
		}
	}
	for _, gone := range []string{"reasoning", "Reasoning", "And more"} {
		if strings.Contains(got, gone) {
			t.Errorf("brief should have dropped %q:\n%s", gone, got)
		}
	}
}

// TestEveryPageHasABriefThatIsShorter: a brief that came out as long as
// the page would mean the sentence ends were never found.
func TestEveryPageHasABriefThatIsShorter(t *testing.T) {
	names, err := manFileNames()
	if err != nil {
		t.Fatal(err)
	}
	var full, brief int
	for _, n := range names {
		text, err := manRead(strings.TrimSuffix(n, ".md"))
		if err != nil {
			t.Fatal(err)
		}
		b := manBrief(text)
		if len(b) > len(text) {
			t.Errorf("%s: the brief is longer than the page", n)
		}
		full += len(text)
		brief += len(b)
	}
	if brief*4 > full*3 {
		t.Errorf("briefs are %d bytes of %d; expected well under three quarters", brief, full)
	}
}

func TestManBriefPrintsTheHeadingAndUsageAndLessOfThePage(t *testing.T) {
	var full, brief bytes.Buffer
	if err := cmdMan(context.Background(), &Shell{}, &full, []string{"landmark"}); err != nil {
		t.Fatal(err)
	}
	if err := cmdMan(context.Background(), &Shell{}, &brief, []string{"--brief", "landmark"}); err != nil {
		t.Fatal(err)
	}
	got := brief.String()
	for _, want := range []string{
		"landmark -- " + commands["landmark"].brief,
		"usage: " + commands["landmark"].usage("landmark"),
		"The avatar moves in --go and --home and in nothing else.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("man --brief landmark should contain %q:\n%s", want, got)
		}
	}
	if brief.Len() >= full.Len() {
		t.Errorf("man --brief landmark is %d bytes, the page %d", brief.Len(), full.Len())
	}
}

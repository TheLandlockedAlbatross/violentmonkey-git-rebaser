package prompt

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func newTestPrompter(stdin string) (*Prompter, *bytes.Buffer) {
	out := &bytes.Buffer{}
	return New(strings.NewReader(stdin), out), out
}

func TestChoice_PicksValidIndex(t *testing.T) {
	p, out := newTestPrompter("2\n")
	got, err := p.Choice("Pick:", []string{"a", "b", "c"}, -1)
	if err != nil {
		t.Fatalf("Choice: %v", err)
	}
	if got != 1 {
		t.Errorf("got %d, want 1", got)
	}
	if !strings.Contains(out.String(), "[2] b") {
		t.Errorf("output should list options; got %q", out.String())
	}
}

func TestChoice_DefaultsOnEmptyInput(t *testing.T) {
	p, _ := newTestPrompter("\n")
	got, err := p.Choice("Pick:", []string{"a", "b", "c"}, 2)
	if err != nil {
		t.Fatalf("Choice: %v", err)
	}
	if got != 2 {
		t.Errorf("got %d, want 2", got)
	}
}

func TestChoice_RetriesOnBadInput(t *testing.T) {
	p, out := newTestPrompter("99\nabc\n3\n")
	got, err := p.Choice("Pick:", []string{"a", "b", "c"}, -1)
	if err != nil {
		t.Fatalf("Choice: %v", err)
	}
	if got != 2 {
		t.Errorf("got %d, want 2", got)
	}
	if !strings.Contains(out.String(), "invalid choice") {
		t.Errorf("expected invalid-choice message in output")
	}
}

func TestChoice_ErrNoInputOnEOF(t *testing.T) {
	p, _ := newTestPrompter("")
	_, err := p.Choice("Pick:", []string{"a"}, -1)
	if !errors.Is(err, ErrNoInput) {
		t.Errorf("got %v, want ErrNoInput", err)
	}
}

func TestText_DefaultUsed(t *testing.T) {
	p, _ := newTestPrompter("\n")
	got, err := p.Text("Name", "default-name")
	if err != nil {
		t.Fatalf("Text: %v", err)
	}
	if got != "default-name" {
		t.Errorf("got %q, want default-name", got)
	}
}

func TestText_NonEmptyRequiredRetries(t *testing.T) {
	p, out := newTestPrompter("\n\nhello\n")
	got, err := p.Text("Name", "")
	if err != nil {
		t.Fatalf("Text: %v", err)
	}
	if got != "hello" {
		t.Errorf("got %q, want hello", got)
	}
	if !strings.Contains(out.String(), "value required") {
		t.Errorf("expected required-value message in output")
	}
}

func TestText_TrimsWhitespace(t *testing.T) {
	p, _ := newTestPrompter("  spaced value  \n")
	got, err := p.Text("Name", "")
	if err != nil {
		t.Fatalf("Text: %v", err)
	}
	if got != "spaced value" {
		t.Errorf("got %q", got)
	}
}

func TestYesNo_AllAliases(t *testing.T) {
	cases := map[string]bool{
		"y\n": true, "Y\n": true, "yes\n": true,
		"n\n": false, "N\n": false, "no\n": false,
	}
	for input, want := range cases {
		t.Run(strings.TrimSpace(input), func(t *testing.T) {
			p, _ := newTestPrompter(input)
			got, err := p.YesNo("ok?", false)
			if err != nil {
				t.Fatalf("YesNo: %v", err)
			}
			if got != want {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestYesNo_DefaultOnEmpty(t *testing.T) {
	for _, def := range []bool{true, false} {
		p, _ := newTestPrompter("\n")
		got, err := p.YesNo("ok?", def)
		if err != nil {
			t.Fatalf("YesNo: %v", err)
		}
		if got != def {
			t.Errorf("default=%v: got %v", def, got)
		}
	}
}

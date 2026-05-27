// Package prompt provides minimal interactive prompts on a stdin/stdout pair.
//
// All prompts route through a Prompter so tests can swap in bytes.Buffer
// streams in place of os.Stdin/os.Stderr. The package does not depend on a
// TTY: an empty/closed stdin causes prompts to return ErrNoInput, letting the
// caller decide whether to treat that as fatal.
package prompt

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Prompter is a stateful prompt source.
// The zero value is not usable; call New.
type Prompter struct {
	in  *bufio.Reader
	out io.Writer
}

// New returns a Prompter that reads from in and writes prompts to out.
func New(in io.Reader, out io.Writer) *Prompter {
	return &Prompter{in: bufio.NewReader(in), out: out}
}

// ErrNoInput signals that the input stream closed before a value was read.
var ErrNoInput = errors.New("prompt: no input available")

// Choice asks the user to pick one option from labels. Returns the zero-based
// index. defaultIdx (>=0) is preselected when the user just presses Enter.
// Use defaultIdx=-1 to require an explicit choice.
func (p *Prompter) Choice(question string, labels []string, defaultIdx int) (int, error) {
	if len(labels) == 0 {
		return 0, errors.New("prompt: no labels provided")
	}
	fmt.Fprintln(p.out, question)
	for i, l := range labels {
		marker := " "
		if i == defaultIdx {
			marker = "*"
		}
		fmt.Fprintf(p.out, " %s [%d] %s\n", marker, i+1, l)
	}
	for {
		if defaultIdx >= 0 {
			fmt.Fprintf(p.out, "Choose 1-%d [default %d]: ", len(labels), defaultIdx+1)
		} else {
			fmt.Fprintf(p.out, "Choose 1-%d: ", len(labels))
		}
		line, err := p.readLine()
		if err != nil {
			return 0, err
		}
		line = strings.TrimSpace(line)
		if line == "" && defaultIdx >= 0 {
			return defaultIdx, nil
		}
		n, err := strconv.Atoi(line)
		if err != nil || n < 1 || n > len(labels) {
			fmt.Fprintln(p.out, "invalid choice; try again")
			continue
		}
		return n - 1, nil
	}
}

// Text asks for free-text input. defaultVal is returned when the user just
// presses Enter; pass "" to require non-empty input.
func (p *Prompter) Text(question, defaultVal string) (string, error) {
	for {
		if defaultVal != "" {
			fmt.Fprintf(p.out, "%s [default %s]: ", question, defaultVal)
		} else {
			fmt.Fprintf(p.out, "%s: ", question)
		}
		line, err := p.readLine()
		if err != nil {
			return "", err
		}
		line = strings.TrimSpace(line)
		if line == "" {
			if defaultVal != "" {
				return defaultVal, nil
			}
			fmt.Fprintln(p.out, "value required; try again")
			continue
		}
		return line, nil
	}
}

// YesNo asks a yes/no question. defaultYes selects the default when the user
// just presses Enter.
func (p *Prompter) YesNo(question string, defaultYes bool) (bool, error) {
	hint := "y/N"
	if defaultYes {
		hint = "Y/n"
	}
	for {
		fmt.Fprintf(p.out, "%s [%s]: ", question, hint)
		line, err := p.readLine()
		if err != nil {
			return false, err
		}
		line = strings.ToLower(strings.TrimSpace(line))
		if line == "" {
			return defaultYes, nil
		}
		switch line {
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		}
		fmt.Fprintln(p.out, "answer y or n")
	}
}

func (p *Prompter) readLine() (string, error) {
	line, err := p.in.ReadString('\n')
	if errors.Is(err, io.EOF) && line == "" {
		return "", ErrNoInput
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("prompt: read input: %w", err)
	}
	return line, nil
}

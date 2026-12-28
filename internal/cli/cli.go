// Package cli implements the prisma command: a non-interactive way for
// scripts and agents to list, read, create and maintain Prisma memo files.
package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/SousiOmine/Prisma/internal/core"
	"github.com/SousiOmine/Prisma/internal/memocheck"
)

// Run executes one prisma command and returns its exit code.
// Exit codes: 0 success, 1 usage or input error, 2 not found or ambiguous
// selector, 3 I/O or internal failure.
func Run(args []string, out, errOut io.Writer, version string) int {
	a := &app{out: out, errOut: errOut, version: version}
	return a.run(args)
}

type app struct {
	c       *core.Core
	out     io.Writer
	errOut  io.Writer
	version string
	json    bool
	// notice is set when a newer CLI release is known. JSON replies carry
	// it as "update"; text replies print it to stderr after the result.
	notice *updateNotice
}

type input struct {
	flags map[string]string
	set   map[string]bool
	bools map[string]bool
	// multi keeps every value of a --flag that may be given more than once.
	multi map[string][]string
	args  []string
	usage string
}

func (in *input) flag(name string) (string, bool) {
	v, ok := in.flags[name]
	return v, ok
}

func (in *input) boolFlag(name string) bool { return in.bools[name] }

// all returns every value given for a repeatable flag, in order.
func (in *input) all(name string) []string { return in.multi[name] }

type cmdSpec struct {
	noun     string
	verb     string
	usage    string
	summary  string
	values   []string
	bools    []string
	flagHelp []string
	// skipUpdateCheck is set on "update" itself, which does its own check.
	skipUpdateCheck bool
	run             func(a *app, in *input) error
}

type cliError struct {
	Code       string
	Message    string
	Exit       int
	Candidates []candidate
	Issues     []memocheck.Issue
}

func (e *cliError) Error() string { return e.Message }

type candidate struct {
	ID    string `json:"id,omitempty"`
	Name  string `json:"name,omitempty"`
	Title string `json:"title,omitempty"`
	Path  string `json:"path,omitempty"`
}

func (c candidate) line() string {
	parts := make([]string, 0, 3)
	if c.ID != "" {
		parts = append(parts, c.ID)
	}
	if c.Title != "" {
		parts = append(parts, c.Title)
	} else if c.Name != "" {
		parts = append(parts, c.Name)
	}
	if c.Path != "" {
		parts = append(parts, c.Path)
	}
	return strings.Join(parts, "  ")
}

type successEnvelope struct {
	OK     bool          `json:"ok"`
	Data   any           `json:"data"`
	Update *updateNotice `json:"update,omitempty"`
}

type errorEnvelope struct {
	OK     bool          `json:"ok"`
	Error  errorBody     `json:"error"`
	Update *updateNotice `json:"update,omitempty"`
}

type errorBody struct {
	Code       string            `json:"code"`
	Message    string            `json:"message"`
	Candidates []candidate       `json:"candidates,omitempty"`
	Issues     []memocheck.Issue `json:"issues,omitempty"`
}

func usageErr(format string, args ...any) *cliError {
	return &cliError{Code: "usage", Message: fmt.Sprintf(format, args...), Exit: 1}
}

func invalidErr(format string, args ...any) *cliError {
	return &cliError{Code: "invalid_argument", Message: fmt.Sprintf(format, args...), Exit: 1}
}

func notFoundErr(code, message string) *cliError {
	return &cliError{Code: code, Message: message, Exit: 2}
}

func ambiguousErr(message string, cands []candidate) *cliError {
	return &cliError{Code: "ambiguous", Message: message, Exit: 2, Candidates: cands}
}

func opError(err error) error {
	if err == nil {
		return nil
	}
	var ce *cliError
	if errors.As(err, &ce) {
		return err
	}
	msg := err.Error()
	var pe *os.PathError
	if errors.As(err, &pe) || errors.Is(err, os.ErrPermission) {
		return &cliError{Code: "io_error", Message: msg, Exit: 3}
	}
	if errors.Is(err, core.ErrNotFound) {
		return &cliError{Code: "not_found", Message: msg, Exit: 2}
	}
	return &cliError{Code: "failed", Message: msg, Exit: 1}
}

func (a *app) emit(data any, text func(w io.Writer) error) error {
	if a.json {
		if err := writeJSON(a.out, successEnvelope{OK: true, Data: data, Update: a.notice}); err != nil {
			return &cliError{Code: "io_error", Message: err.Error(), Exit: 3}
		}
		return nil
	}
	if text != nil {
		if err := text(a.out); err != nil {
			return &cliError{Code: "io_error", Message: err.Error(), Exit: 3}
		}
	}
	return nil
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func (a *app) report(err error) int {
	var ce *cliError
	if !errors.As(err, &ce) {
		ce = &cliError{Code: "failed", Message: err.Error(), Exit: 1}
	}
	if ce.Exit == 0 {
		ce.Exit = 1
	}
	if a.json {
		_ = writeJSON(a.out, errorEnvelope{
			OK: false,
			Error: errorBody{
				Code: ce.Code, Message: ce.Message,
				Candidates: ce.Candidates, Issues: ce.Issues,
			},
			Update: a.notice,
		})
		return ce.Exit
	}
	fmt.Fprintln(a.errOut, "prisma: "+ce.Message)
	for _, c := range ce.Candidates {
		if line := c.line(); line != "" {
			fmt.Fprintln(a.errOut, "  "+line)
		}
	}
	for _, is := range ce.Issues {
		fmt.Fprintf(a.errOut, "%s: %s\n", is.Severity, is.Message)
	}
	return ce.Exit
}

func (a *app) run(args []string) int {
	args, jsonMode := extractFlag(args, "--json")
	a.json = jsonMode
	args, helpFlag := extractFlag(args, "-h", "--help")
	if len(args) > 0 && args[0] == "help" {
		args = args[1:]
		helpFlag = true
	}
	specs := commandSpecs()

	if len(args) > 0 && (args[0] == "version" || args[0] == "--version") && !helpFlag {
		if err := a.printResultVersion(); err != nil {
			return a.report(err)
		}
		return 0
	}
	if helpFlag || len(args) == 0 {
		a.printHelp(specs, args)
		return 0
	}

	spec, tokens, err := lookupSpec(specs, args)
	if err != nil {
		return a.report(err)
	}
	in, perr := parseInput(tokens, spec)
	if perr != nil {
		return a.report(perr)
	}

	c, cerr := core.New()
	if cerr != nil {
		return a.report(&cliError{Code: "internal", Message: "Prismaの設定を開けません: " + cerr.Error(), Exit: 3})
	}
	defer c.Close()
	a.c = c
	if !spec.skipUpdateCheck {
		a.prepareUpdateNotice()
	}
	if rerr := spec.run(a, in); rerr != nil {
		code := a.report(rerr)
		a.printUpdateNotice()
		return code
	}
	a.printUpdateNotice()
	return 0
}

func (a *app) printResultVersion() error {
	data := struct {
		Version string `json:"version"`
	}{Version: a.version}
	return a.emit(data, func(w io.Writer) error {
		_, err := fmt.Fprintln(w, a.version)
		return err
	})
}

func lookupSpec(specs []cmdSpec, args []string) (*cmdSpec, []string, *cliError) {
	noun := args[0]
	var nounSpecs []*cmdSpec
	for i := range specs {
		if specs[i].noun == noun {
			nounSpecs = append(nounSpecs, &specs[i])
		}
	}
	if len(nounSpecs) == 0 {
		return nil, nil, usageErr("不明なコマンドです: %s。prisma --help を参照してください", noun)
	}
	for _, s := range nounSpecs {
		if s.verb == "" {
			return s, args[1:], nil
		}
	}
	if len(args) < 2 || strings.HasPrefix(args[1], "-") {
		return nil, nil, usageErr("%s のサブコマンドを指定してください。prisma %s --help を参照してください", noun, noun)
	}
	for _, s := range nounSpecs {
		if s.verb == args[1] {
			return s, args[2:], nil
		}
	}
	return nil, nil, usageErr("不明なコマンドです: %s %s。prisma %s --help を参照してください", noun, args[1], noun)
}

func parseInput(tokens []string, spec *cmdSpec) (*input, *cliError) {
	in := &input{
		flags: make(map[string]string),
		set:   make(map[string]bool),
		bools: make(map[string]bool),
		multi: make(map[string][]string),
		usage: spec.usage,
	}
	values := make(map[string]bool, len(spec.values))
	for _, v := range spec.values {
		values[v] = true
	}
	bools := make(map[string]bool, len(spec.bools))
	for _, b := range spec.bools {
		bools[b] = true
	}
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if tok == "--" {
			in.args = append(in.args, tokens[i+1:]...)
			break
		}
		if strings.HasPrefix(tok, "--") && len(tok) > 2 {
			name, val, hasEq := strings.Cut(tok[2:], "=")
			switch {
			case values[name]:
				if !hasEq {
					if i+1 >= len(tokens) {
						return nil, usageErr("--%s の値がありません。使い方: %s", name, spec.usage)
					}
					i++
					val = tokens[i]
				}
				in.flags[name] = val
				in.multi[name] = append(in.multi[name], val)
				in.set[name] = true
			case bools[name]:
				on := true
				if hasEq {
					switch val {
					case "true":
						on = true
					case "false":
						on = false
					default:
						return nil, usageErr("--%s には true か false を指定してください", name)
					}
				}
				in.bools[name] = on
				in.set[name] = true
			default:
				return nil, usageErr("不明なオプションです: --%s。使い方: %s", name, spec.usage)
			}
			continue
		}
		if strings.HasPrefix(tok, "-") && tok != "-" {
			return nil, usageErr("不明なオプションです: %s。使い方: %s", tok, spec.usage)
		}
		in.args = append(in.args, tok)
	}
	return in, nil
}

func extractFlag(args []string, names ...string) ([]string, bool) {
	out := make([]string, 0, len(args))
	found := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			out = append(out, args[i:]...)
			break
		}
		hit := false
		for _, n := range names {
			if arg == n {
				hit = true
				break
			}
		}
		if hit {
			found = true
			continue
		}
		out = append(out, arg)
	}
	return out, found
}

func (a *app) printHelp(specs []cmdSpec, args []string) {
	if len(args) == 0 {
		a.printRootHelp(specs)
		return
	}
	noun := args[0]
	hasNoun := false
	for _, s := range specs {
		if s.noun == noun {
			hasNoun = true
			break
		}
	}
	if !hasNoun {
		a.printRootHelp(specs)
		return
	}
	for _, s := range specs {
		if s.noun != noun {
			continue
		}
		if s.verb == "" {
			a.printSpecHelp(s)
			return
		}
		if len(args) >= 2 && s.verb == args[1] {
			a.printSpecHelp(s)
			return
		}
	}
	a.printNounHelp(specs, noun)
}

func (a *app) printRootHelp(specs []cmdSpec) {
	w := a.out
	fmt.Fprintln(w, "Prisma CLI")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "使い方:")
	fmt.Fprintln(w, "  prisma <command> [options]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "コマンド:")
	for _, s := range specs {
		fmt.Fprintf(w, "  %s\n      %s\n", s.usage, s.summary)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "共通オプション:")
	fmt.Fprintln(w, "  --json      結果をJSONで出力する")
	fmt.Fprintln(w, "  -h, --help  使い方を表示する")
	fmt.Fprintln(w, "  --version   バージョンを表示する")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "コマンドごとの詳細: prisma <command> --help")
}

func (a *app) printNounHelp(specs []cmdSpec, noun string) {
	w := a.out
	fmt.Fprintf(w, "prisma %s\n\nコマンド:\n", noun)
	for _, s := range specs {
		if s.noun != noun {
			continue
		}
		fmt.Fprintf(w, "  %s\n      %s\n", s.usage, s.summary)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "共通オプション: --json, -h/--help")
}

func (a *app) printSpecHelp(s cmdSpec) {
	w := a.out
	fmt.Fprintln(w, s.usage)
	fmt.Fprintln(w)
	fmt.Fprintln(w, s.summary)
	if len(s.flagHelp) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "オプション:")
		for _, line := range s.flagHelp {
			fmt.Fprintln(w, "  "+line)
		}
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "共通オプション:")
	fmt.Fprintln(w, "  --json      結果をJSONで出力する")
}

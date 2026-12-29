package cli

import (
	"slices"
	"strings"
)

func parseInput(tokens []string, spec *cmdSpec) (*input, *cliError) {
	in := &input{
		flags: make(map[string]string),
		set:   make(map[string]bool),
		bools: make(map[string]bool),
		multi: make(map[string][]string),
		usage: spec.usage,
	}
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if tok == "--" {
			in.args = append(in.args, tokens[i+1:]...)
			break
		}
		if strings.HasPrefix(tok, "--") && len(tok) > 2 {
			next, err := in.parseLongFlag(tokens, i, spec)
			if err != nil {
				return nil, err
			}
			i = next
			continue
		}
		if strings.HasPrefix(tok, "-") && tok != "-" {
			return nil, usageErr("不明なオプションです: %s。使い方: %s", tok, spec.usage)
		}
		in.args = append(in.args, tok)
	}
	return in, nil
}

// parseLongFlag handles the --name[=value] token at tokens[i] and returns the
// index of the last token it consumed.
func (in *input) parseLongFlag(tokens []string, i int, spec *cmdSpec) (int, *cliError) {
	name, val, hasEq := strings.Cut(tokens[i][2:], "=")
	usage := spec.usage
	switch {
	case slices.Contains(spec.values, name):
		if !hasEq {
			if i+1 >= len(tokens) {
				return i, usageErr("--%s の値がありません。使い方: %s", name, usage)
			}
			i++
			val = tokens[i]
		}
		in.flags[name] = val
		in.multi[name] = append(in.multi[name], val)
		in.set[name] = true
	case slices.Contains(spec.bools, name):
		on, err := parseBoolFlag(name, val, hasEq)
		if err != nil {
			return i, err
		}
		in.bools[name] = on
		in.set[name] = true
	default:
		return i, usageErr("不明なオプションです: --%s。使い方: %s", name, usage)
	}
	return i, nil
}

func parseBoolFlag(name, val string, hasEq bool) (bool, *cliError) {
	if !hasEq {
		return true, nil
	}
	switch val {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, usageErr("--%s には true か false を指定してください", name)
	}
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

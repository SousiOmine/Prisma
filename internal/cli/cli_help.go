package cli

import "fmt"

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

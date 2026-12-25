// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/urfave/cli/v3"

	"altlinux.space/alt-atomic/selenite/internal/i18n"
	"altlinux.space/alt-atomic/selenite/internal/serve"
)

var errOutRequired = errors.New("-out is required")

type page struct {
	name string
	body string
}

type docFlag interface {
	cli.Flag
	cli.DocGenerationFlag
}

func main() {
	lang := flag.String("lang", i18n.DefaultLanguage, "language of the generated text")
	out := flag.String("out", "", "output directory")
	flag.Parse()

	if *out == "" {
		fmt.Fprintln(os.Stderr, "docs-generator:", errOutRequired)
		os.Exit(1)
	}

	// The command tree is localized with the process locale.
	_ = os.Setenv("LC_ALL", *lang)

	tr := i18n.FromEnviron(os.Environ())
	if err := writePages(*out, renderPages(tr, serve.AppCmd(nil))); err != nil {
		fmt.Fprintln(os.Stderr, "docs-generator:", err)
		os.Exit(1)
	}
}

func writePages(out string, pages []page) error {
	if err := os.MkdirAll(out, 0o750); err != nil {
		return fmt.Errorf("create %s: %w", out, err)
	}
	for _, p := range pages {
		path := filepath.Join(out, p.name)
		body := strings.TrimRight(p.body, "\n") + "\n"
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			return fmt.Errorf("write %s: %w", path, err)
		}
	}
	return nil
}

func renderPages(tr *i18n.Translator, app *cli.Command) []page {
	pages := []page{{"index.md", renderIndex(tr, app)}}
	for _, cmd := range commands(app) {
		var sb strings.Builder
		renderCommand(tr, &sb, cmd, cmd.Name, 0)
		pages = append(pages, page{cmd.Name + ".md", sb.String()})
	}
	return pages
}

func renderIndex(tr *i18n.Translator, app *cli.Command) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "# %s\n\n", tr.Get("SSH command reference"))
	fmt.Fprintf(&sb, "```\n%s\n```\n\n", app.UsageText)
	for _, cmd := range commands(app) {
		renderIndexItem(&sb, cmd, cmd.Name, cmd.Name+".md", 0)
	}
	fmt.Fprintf(&sb, "\n## %s\n\n", tr.Get("Notation"))
	fmt.Fprintf(&sb, "- %s\n", tr.Get("`<name>` — required argument, `[name]` — optional argument"))
	fmt.Fprintf(&sb, "- %s\n", tr.Get("`...` — the argument may be repeated"))
	fmt.Fprintf(&sb, "- %s\n", tr.Get("`[options]` — the flags listed under %s", tr.Get("Options")))
	return sb.String()
}

func renderIndexItem(sb *strings.Builder, cmd *cli.Command, path, page string, depth int) {
	link := page
	if depth > 0 {
		link += "#" + anchor(path)
	}
	fmt.Fprintf(sb, "%s- [`%s`](%s) — %s\n", strings.Repeat("  ", depth), path, link, cmd.Usage)
	for _, sub := range commands(cmd) {
		renderIndexItem(sb, sub, path+" "+sub.Name, page, depth+1)
	}
}

// anchor returns the heading anchor of the command section on its page.
func anchor(path string) string {
	return strings.ReplaceAll(strings.ToLower(path), " ", "-")
}

func renderCommand(tr *i18n.Translator, sb *strings.Builder, cmd *cli.Command, path string, depth int) {
	fmt.Fprintf(sb, "%s `%s`\n\n", strings.Repeat("#", depth+1), path)
	if cmd.Usage != "" {
		fmt.Fprintf(sb, "%s\n\n", cmd.Usage)
	}
	if cmd.Description != "" {
		fmt.Fprintf(sb, "%s\n\n", cmd.Description)
	}
	fmt.Fprintf(sb, "```\n%s\n```\n\n", synopsis(cmd, path))

	if flags := docFlags(cmd.VisibleFlags()); len(flags) > 0 {
		fmt.Fprintf(sb, "%s %s\n\n", strings.Repeat("#", depth+2), tr.Get("Options"))
		fmt.Fprintf(sb, "| %s | %s |\n| --- | --- |\n", tr.Get("Flag"), tr.Get("Description"))
		for _, f := range flags {
			fmt.Fprintf(sb, "| %s | %s |\n", flagNames(f), flagUsage(tr, f))
		}
		sb.WriteString("\n\n")
	}

	if examples, _ := cmd.Metadata["examples"].([]string); len(examples) > 0 {
		fmt.Fprintf(sb, "%s %s\n\n```bash\n%s\n```\n\n", strings.Repeat("#", depth+2), tr.Get("Examples"), strings.Join(examples, "\n"))
	}

	for _, sub := range commands(cmd) {
		renderCommand(tr, sb, sub, path+" "+sub.Name, depth+1)
	}
}

func synopsis(cmd *cli.Command, path string) string {
	s := "ssh <server> " + path
	if len(commands(cmd)) > 0 {
		s += " <command> [command options]"
	}
	hasFlags := len(cmd.VisibleFlags()) > 0
	if hasFlags && cmd.StopOnNthArg != nil {
		s += " [options]"
	}
	if cmd.ArgsUsage != "" {
		s += " " + cmd.ArgsUsage
	}
	if hasFlags && cmd.StopOnNthArg == nil {
		s += " [options]"
	}
	return s
}

func flagNames(f docFlag) string {
	names := f.Names()
	parts := make([]string, 0, len(names))
	for _, name := range names {
		prefix := "--"
		if len(name) == 1 {
			prefix = "-"
		}
		parts = append(parts, "`"+prefix+name+"`")
	}
	return strings.Join(parts, ", ")
}

func flagUsage(tr *i18n.Translator, f docFlag) string {
	usage := f.GetUsage()
	if def := defaultValue(f); def != "" {
		usage += " (" + tr.Get("default: %s", def) + ")"
	}
	return usage
}

// defaultValue returns the default value of the flag for documentation,
// or an empty string when it should not be shown.
func defaultValue(f docFlag) string {
	if def := f.GetDefaultText(); def != "" {
		return def
	}
	if !f.IsDefaultVisible() {
		return ""
	}
	value := fmt.Sprintf("%v", f.Get())
	if value == "" || value == "false" || value == "0" {
		return ""
	}
	return value
}

func docFlags(flags []cli.Flag) []docFlag {
	result := make([]docFlag, 0, len(flags))
	for _, f := range flags {
		if df, ok := f.(docFlag); ok {
			result = append(result, df)
		}
	}
	return result
}

// commands returns the visible commands without the generated help command.
func commands(cmd *cli.Command) []*cli.Command {
	visible := cmd.VisibleCommands()
	result := make([]*cli.Command, 0, len(visible))
	for _, sub := range visible {
		if sub.Name == "help" {
			continue
		}
		result = append(result, sub)
	}
	return result
}

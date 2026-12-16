package cli

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"
)

func (a *App) runConsole() error {
	if a.Interactive {
		fmt.Fprintf(a.Out, "FortForge console - %s\n", a.BaseURL)
		fmt.Fprintf(a.Out, "Partner key: %s\n", maskKey(a.APIKey))
		fmt.Fprintln(a.Out, `Type "help" for commands, "exit" to quit.`)
		fmt.Fprintln(a.Out)
	}

	reader := bufio.NewReader(a.In)
	for {
		if a.Interactive {
			fmt.Fprint(a.Out, "fortforge> ")
		}
		line, readErr := reader.ReadString('\n')
		line = strings.TrimSpace(line)
		if line != "" {
			tokens, err := tokenize(line)
			if err != nil {
				fmt.Fprintf(a.Err, "error: %v\n", err)
			} else {
				quit, err := a.runConsoleLine(tokens)
				if err != nil {
					if !errors.Is(err, flag.ErrHelp) {
						a.printError(err)
					}
				} else if quit {
					return nil
				}
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return nil
			}
			return readErr
		}
	}
}

func (a *App) runConsoleLine(args []string) (bool, error) {
	if len(args) == 0 {
		return false, nil
	}
	name := strings.ToLower(args[0])
	rest := args[1:]

	switch name {
	case "exit", "quit":
		return true, nil
	case "help", "?":
		if len(rest) > 0 && rest[0] != "help" && rest[0] != "?" {
			return false, a.consoleCommandHelp(rest[0])
		}
		a.printConsoleHelp()
		return false, nil
	case "json":
		return false, a.consoleJSON(rest)
	case "compact":
		return false, a.consoleCompact(rest)
	case "verbose":
		return false, a.consoleVerbose(rest)
	case "key":
		return false, a.consoleKey(rest)
	case "base":
		return false, a.consoleBase(rest)
	case "console":
		return false, errors.New("already in the console")
	}

	handler, ok := a.commands()[name]
	if !ok {
		if suggestion := suggestCommand(name, a.commands()); suggestion != "" {
			return false, fmt.Errorf("unknown command %q; did you mean %q? type \"help\" for commands", name, suggestion)
		}
		return false, fmt.Errorf("unknown command %q; type \"help\" for commands", name)
	}

	snapshot := a.snapshot()
	defer a.restore(snapshot)
	return false, handler(rest)
}

// consoleCommandHelp prints the flag help of one command inside the console.
func (a *App) consoleCommandHelp(name string) error {
	handler, ok := a.commands()[strings.ToLower(name)]
	if !ok {
		return fmt.Errorf("unknown command %q; type \"help\" for commands", name)
	}
	snapshot := a.snapshot()
	defer a.restore(snapshot)
	if err := handler([]string{"--help"}); err != nil && !errors.Is(err, flag.ErrHelp) {
		return err
	}
	return nil
}

func (a *App) consoleJSON(args []string) error {
	return a.consoleToggle(args, "json", &a.JSON)
}

func (a *App) consoleCompact(args []string) error {
	return a.consoleToggle(args, "compact", &a.Compact)
}

func (a *App) consoleVerbose(args []string) error {
	return a.consoleToggle(args, "verbose", &a.Verbose)
}

func (a *App) consoleToggle(args []string, name string, value *bool) error {
	if len(args) == 0 {
		fmt.Fprintf(a.Out, "%s is %s\n", name, onOff(*value))
		return nil
	}
	if len(args) > 1 {
		return fmt.Errorf("usage: %s on|off", name)
	}
	switch strings.ToLower(args[0]) {
	case "on", "true", "1":
		*value = true
	case "off", "false", "0":
		*value = false
	default:
		return fmt.Errorf("usage: %s on|off", name)
	}
	fmt.Fprintf(a.Out, "%s is %s\n", name, onOff(*value))
	return nil
}

func (a *App) consoleKey(args []string) error {
	if len(args) == 0 {
		fmt.Fprintf(a.Out, "partner key: %s\n", maskKey(a.APIKey))
		return nil
	}
	if len(args) > 1 {
		return errors.New("usage: key <partner-key>")
	}
	a.APIKey = strings.TrimSpace(args[0])
	fmt.Fprintf(a.Out, "partner key: %s\n", maskKey(a.APIKey))
	return nil
}

func (a *App) consoleBase(args []string) error {
	if len(args) == 0 {
		fmt.Fprintf(a.Out, "base url: %s\n", a.BaseURL)
		return nil
	}
	if len(args) > 1 {
		return errors.New("usage: base <url>")
	}
	base := strings.TrimRight(strings.TrimSpace(args[0]), "/")
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		return errors.New("base URL must start with http:// or https://")
	}
	a.BaseURL = base
	fmt.Fprintf(a.Out, "base url: %s\n", a.BaseURL)
	return nil
}

func (a *App) printConsoleHelp() {
	fmt.Fprintln(a.Out, "Commands:")
	tw := tabwriter.NewWriter(a.Out, 0, 2, 2, ' ', 0)
	rows := [][2]string{
		{"builds [query] [flags]", "List builds"},
		{"build <id|version>", "Show one build (--full for partner data)"},
		{"full [query] [flags]", "List full partner build records"},
		{"search <query> [flags]", "Search builds"},
		{"download <id|version>", "Get a download link (--direct, --open)"},
		{"tags [query] [flags]", "List tags"},
		{"stats [query] [flags]", "Show statistics"},
		{"archive [query] [flags]", "List archive files"},
		{"meta", "Show API capabilities"},
		{"openapi", "Show the OpenAPI description"},
		{"shop [date]", "Show item shop JSON"},
		{"aes [id|version] [flags]", "List AES records or show one (partner)"},
		{"changes [flags]", "Read the change feed (partner)"},
		{"completion <shell>", "Print a shell completion script"},
		{"help", "Show this help"},
		{"json on|off", "Toggle JSON output"},
		{"compact on|off", "Toggle compact JSON"},
		{"verbose on|off", "Toggle request logging"},
		{"key <key>", "Set the partner key for this session"},
		{"base <url>", "Set the API base URL"},
		{"exit", "Quit"},
	}
	for _, row := range rows {
		fmt.Fprintf(tw, "  %s\t%s\n", row[0], row[1])
	}
	tw.Flush()
	fmt.Fprintln(a.Out)
	fmt.Fprintln(a.Out, `Console commands accept the same flags as the CLI. Run "fortforge help <command>" outside the console for full flag help.`)
}

func tokenize(line string) ([]string, error) {
	var tokens []string
	var current strings.Builder
	var quote rune
	hasToken := false

	for _, r := range line {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				current.WriteRune(r)
				hasToken = true
			}
		case r == '\'' || r == '"':
			quote = r
			hasToken = true
		case unicode.IsSpace(r):
			if hasToken {
				tokens = append(tokens, current.String())
				current.Reset()
				hasToken = false
			}
		default:
			current.WriteRune(r)
			hasToken = true
		}
	}

	if quote != 0 {
		return nil, errors.New("unterminated quote")
	}
	if hasToken {
		tokens = append(tokens, current.String())
	}
	return tokens, nil
}

func maskKey(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return "not set"
	}
	if len(key) <= 8 {
		return "set"
	}
	return "set (" + key[:8] + "..." + key[len(key)-4:] + ")"
}

func onOff(value bool) string {
	if value {
		return "on"
	}
	return "off"
}

func stdinIsTerminal() bool {
	info, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

type globalsSnapshot struct {
	json    bool
	compact bool
	verbose bool
	apiKey  string
	baseURL string
	timeout time.Duration
}

func (a *App) snapshot() globalsSnapshot {
	return globalsSnapshot{
		json:    a.JSON,
		compact: a.Compact,
		verbose: a.Verbose,
		apiKey:  a.APIKey,
		baseURL: a.BaseURL,
		timeout: a.Timeout,
	}
}

func (a *App) restore(snapshot globalsSnapshot) {
	a.JSON = snapshot.json
	a.Compact = snapshot.compact
	a.Verbose = snapshot.verbose
	a.APIKey = snapshot.apiKey
	a.BaseURL = snapshot.baseURL
	a.Timeout = snapshot.timeout
}

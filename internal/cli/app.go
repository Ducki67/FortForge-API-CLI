package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync"
	"time"

	"fortforge/internal/api"
)

// App holds the state shared by all commands.
type App struct {
	BaseURL string
	APIKey  string
	JSON    bool
	Compact bool
	Verbose bool
	Timeout time.Duration
	Version string

	In          io.Reader
	Out         io.Writer
	Err         io.Writer
	Interactive bool
	Ctx         context.Context

	flagAPIKey  string
	flagBaseURL string
	flagTimeout time.Duration

	errMu sync.Mutex
}

func Run(version string, args []string, in io.Reader, out, errOut io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	app := &App{
		BaseURL:     envOr("FORTFORGE_BASE_URL", "https://fortforge.co.uk"),
		APIKey:      strings.TrimSpace(os.Getenv("FORTFORGE_API_KEY")),
		Timeout:     30 * time.Second,
		Version:     version,
		In:          in,
		Out:         out,
		Err:         errOut,
		Interactive: stdinIsTerminal(),
		Ctx:         ctx,
	}

	root := flag.NewFlagSet("fortforge", flag.ContinueOnError)
	root.SetOutput(io.Discard)
	root.Usage = func() {}
	var showVersion bool
	root.BoolVar(&app.JSON, "json", false, "output JSON")
	root.BoolVar(&app.JSON, "j", false, "output JSON (shorthand)")
	root.BoolVar(&app.Compact, "compact", false, "compact JSON output")
	root.BoolVar(&app.Verbose, "verbose", false, "log requests to stderr")
	root.BoolVar(&app.Verbose, "v", false, "log requests to stderr (shorthand)")
	root.StringVar(&app.flagAPIKey, "api-key", "", "partner API key")
	root.StringVar(&app.flagBaseURL, "base-url", app.BaseURL, "API base URL")
	root.DurationVar(&app.flagTimeout, "timeout", app.Timeout, "HTTP timeout")
	root.BoolVar(&showVersion, "version", false, "print the version")

	flags, positional := splitFlags(root, args, true)
	if err := root.Parse(flags); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			app.printRootUsage()
			return 0
		}
		fmt.Fprintf(app.Err, "fortforge: %v\n", err)
		return 1
	}
	app.applyGlobals()

	if showVersion {
		fmt.Fprintf(app.Out, "fortforge %s\n", version)
		return 0
	}

	if len(positional) == 0 {
		if app.Interactive {
			if err := app.runConsole(); err != nil {
				app.printError(err)
				return 1
			}
			return 0
		}
		app.printRootUsage()
		return 0
	}

	command, rest := positional[0], positional[1:]
	if command == "--help" || command == "-h" || command == "-help" {
		app.printRootUsage()
		return 0
	}
	if command == "help" {
		if len(rest) == 0 || rest[0] == "help" || rest[0] == "--help" || rest[0] == "-h" {
			app.printRootUsage()
			return 0
		}
		command, rest = rest[0], []string{"--help"}
	}

	handler, ok := app.commands()[command]
	if !ok {
		fmt.Fprintf(app.Err, "fortforge: unknown command %q\n", command)
		if suggestion := suggestCommand(command, app.commands()); suggestion != "" {
			fmt.Fprintf(app.Err, "Did you mean %q?\n", suggestion)
		}
		fmt.Fprintln(app.Err, `Run "fortforge help" for usage.`)
		return 1
	}
	if err := handler(rest); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		app.printError(err)
		return 1
	}
	return 0
}

func (a *App) commands() map[string]func([]string) error {
	return map[string]func([]string) error{
		"builds":     a.cmdBuilds,
		"ls":         a.cmdBuilds,
		"list":       a.cmdBuilds,
		"build":      a.cmdBuild,
		"get":        a.cmdBuild,
		"full":       a.cmdFullBuilds,
		"search":     a.cmdSearch,
		"download":   a.cmdDownload,
		"dl":         a.cmdDownload,
		"tags":       a.cmdTags,
		"stats":      a.cmdStats,
		"archive":    a.cmdArchive,
		"meta":       a.cmdMeta,
		"openapi":    a.cmdOpenAPI,
		"shop":       a.cmdShop,
		"aes":        a.cmdAES,
		"changes":    a.cmdChanges,
		"completion": a.cmdCompletion,
		"console":    a.cmdConsole,
		"version":    a.cmdVersion,
	}
}

func (a *App) newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	a.flagAPIKey = ""
	a.flagBaseURL = a.BaseURL
	a.flagTimeout = a.Timeout

	fs.BoolVar(&a.JSON, "json", a.JSON, "output JSON")
	fs.BoolVar(&a.JSON, "j", a.JSON, "output JSON (shorthand)")
	fs.BoolVar(&a.Compact, "compact", a.Compact, "compact JSON output")
	fs.BoolVar(&a.Verbose, "verbose", a.Verbose, "log requests to stderr")
	fs.BoolVar(&a.Verbose, "v", a.Verbose, "log requests to stderr (shorthand)")
	fs.StringVar(&a.flagAPIKey, "api-key", "", "partner API key")
	fs.StringVar(&a.flagBaseURL, "base-url", a.BaseURL, "API base URL")
	fs.DurationVar(&a.flagTimeout, "timeout", a.Timeout, "HTTP timeout")
	return fs
}

func (a *App) parse(fs *flag.FlagSet, args []string) ([]string, error) {
	flags, positional := splitFlags(fs, args, false)
	if err := fs.Parse(flags); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil, err
		}
		return nil, fmt.Errorf("%v (run \"fortforge help %s\")", err, fs.Name())
	}
	a.applyGlobals()
	return positional, nil
}

func (a *App) applyGlobals() {
	if key := strings.TrimSpace(a.flagAPIKey); key != "" {
		a.APIKey = key
	}
	if base := strings.TrimSpace(a.flagBaseURL); base != "" {
		a.BaseURL = strings.TrimRight(base, "/")
	}
	if a.flagTimeout > 0 {
		a.Timeout = a.flagTimeout
	}
}

func (a *App) usage(fs *flag.FlagSet, synopsis, summary string) {
	fmt.Fprintf(a.Out, "%s\n\nUsage:\n  fortforge %s\n\nFlags:\n", summary, synopsis)
	old := fs.Output()
	fs.SetOutput(a.Out)
	fs.PrintDefaults()
	fs.SetOutput(old)
}

func (a *App) requireKey() error {
	if strings.TrimSpace(a.APIKey) == "" {
		return errors.New("this command needs a partner API key: set FORTFORGE_API_KEY or pass --api-key")
	}
	return nil
}

func (a *App) client() *api.Client {
	client := api.New(a.BaseURL, a.APIKey, a.Timeout, "fortforge-cli/"+a.Version)
	if a.Verbose {
		client.Logf = func(format string, args ...any) {
			a.errMu.Lock()
			defer a.errMu.Unlock()
			fmt.Fprintf(a.Err, "debug: "+format+"\n", args...)
		}
	}
	client.RetryHook = func(_ int, wait time.Duration) {
		if wait > 0 {
			a.errMu.Lock()
			defer a.errMu.Unlock()
			fmt.Fprintf(a.Err, "rate limited; retrying in %s...\n", wait.Round(time.Second))
		}
	}
	return client
}

// context returns the command context, which is cancelled on Ctrl+C.
func (a *App) context() context.Context {
	if a.Ctx != nil {
		return a.Ctx
	}
	return context.Background()
}

func (a *App) printError(err error) {
	if errors.Is(err, context.Canceled) {
		fmt.Fprintln(a.Err, "fortforge: canceled")
		return
	}
	fmt.Fprintf(a.Err, "fortforge: %v\n", err)
	var apiErr *api.Error
	if !errors.As(err, &apiErr) {
		return
	}
	switch apiErr.Code {
	case "missing_api_key":
		fmt.Fprintln(a.Err, "hint: set FORTFORGE_API_KEY or pass --api-key")
	case "invalid_api_key":
		fmt.Fprintln(a.Err, "hint: check the API key in FORTFORGE_API_KEY or --api-key")
	case "insufficient_scope":
		fmt.Fprintln(a.Err, "hint: this partner key lacks the scope required by the endpoint")
	case "rate_limited":
		fmt.Fprintln(a.Err, "hint: wait a moment and try again")
	case "download_unavailable":
		fmt.Fprintln(a.Err, "hint: this build has no download right now")
	case "aes_unavailable":
		fmt.Fprintln(a.Err, "hint: this build has no AES keys")
	case "partner_download_unavailable":
		fmt.Fprintln(a.Err, "hint: this build is not available as a direct partner download")
	case "ambiguous_build_version":
		fmt.Fprintln(a.Err, "hint: pass the build ID instead of a version")
	}
	if apiErr.StatusCode >= 500 {
		fmt.Fprintln(a.Err, "hint: the API returned a server error; retry shortly")
	}
}

func (a *App) printRootUsage() {
	fmt.Fprintf(a.Out, `fortforge - a CLI for the FortForge Builds API

Usage:
  fortforge [global flags] <command> [arguments] [flags]
  fortforge                     start the interactive console

Commands:
  builds [query]        List builds
  build <id|version>    Show one build
  full [query]          List full partner build records
  search <query>        Search builds
  download <id|version> Get a download link
  tags                  List tags
  stats                 Show catalogue statistics
  archive [query]       List archive files
  meta                  Show API capabilities
  openapi               Show the OpenAPI description
  shop [date]           Show item shop JSON
  aes [id|version]      List AES records or show one build's keys
  changes               Read the change feed
  completion <shell>    Print a shell completion script
  console               Start the interactive console
  version               Print the version
  help [command]        Show help

Global flags:
  -j, --json            Output JSON
      --compact         Compact JSON output
  -v, --verbose         Log requests to stderr
      --api-key KEY     Partner API key (or FORTFORGE_API_KEY)
      --base-url URL    API base URL (default %s)
      --timeout DUR     HTTP timeout (default %s)
      --version         Print the version

Run "fortforge help <command>" for command flags.
`, a.BaseURL, a.Timeout)
}

// suggestCommand returns the closest command name when it is a likely typo.
func suggestCommand(name string, commands map[string]func([]string) error) string {
	best := ""
	bestDistance := 3
	for candidate := range commands {
		distance := editDistance(name, candidate)
		if distance < bestDistance || (distance == bestDistance && candidate < best) {
			best, bestDistance = candidate, distance
		}
	}
	return best
}

func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	curr := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		curr[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			curr[j] = min(prev[j]+1, min(curr[j-1]+1, prev[j-1]+cost))
		}
		prev, curr = curr, prev
	}
	return prev[len(b)]
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

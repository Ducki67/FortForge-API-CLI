package cli

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"fortforge/internal/api"
)

func TestTokenize(t *testing.T) {
	tests := []struct {
		line    string
		want    []string
		wantErr bool
	}{
		{line: `builds --search v7.40`, want: []string{"builds", "--search", "v7.40"}},
		{line: `search "Chapter 1"`, want: []string{"search", "Chapter 1"}},
		{line: `search 'Season 7'`, want: []string{"search", "Season 7"}},
		{line: `search ""`, want: []string{"search", ""}},
		{line: `search "unterminated`, wantErr: true},
	}

	for _, test := range tests {
		got, err := tokenize(test.line)
		if test.wantErr {
			if err == nil {
				t.Errorf("tokenize(%q): expected an error", test.line)
			}
			continue
		}
		if err != nil {
			t.Errorf("tokenize(%q): %v", test.line, err)
			continue
		}
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("tokenize(%q) = %v, want %v", test.line, got, test.want)
		}
	}
}

func TestHumanInt(t *testing.T) {
	tests := map[int64]string{
		0:      "0",
		999:    "999",
		1000:   "1,000",
		6582:   "6,582",
		618215: "618,215",
		-1234:  "-1,234",
	}
	for input, want := range tests {
		if got := humanInt(input); got != want {
			t.Errorf("humanInt(%d) = %q, want %q", input, got, want)
		}
	}
}

func TestHumanBytes(t *testing.T) {
	tests := map[int64]string{
		0:           "-",
		512:         "512 B",
		1024:        "1.00 KiB",
		105226699:   "100.35 MiB",
		15214921646: "14.17 GiB",
	}
	for input, want := range tests {
		if got := humanBytes(input); got != want {
			t.Errorf("humanBytes(%d) = %q, want %q", input, got, want)
		}
	}
}

func TestIsUUID(t *testing.T) {
	valid := "855fd721-fb75-43bd-b78a-d74b19a50301"
	if !isUUID(valid) {
		t.Errorf("isUUID(%q) = false", valid)
	}
	for _, invalid := range []string{"", "v7.40", "855fd721", "855fd721-fb75-43bd-b78a"} {
		if isUUID(invalid) {
			t.Errorf("isUUID(%q) = true", invalid)
		}
	}
}

func TestNormalizeVersion(t *testing.T) {
	tests := map[string]string{
		"v7.40":             "7.40",
		" V7.40 ":           "7.40",
		"v7.40  - iOS .IPA": "7.40 - ios .ipa",
		"7.40":              "7.40",
	}
	for input, want := range tests {
		if got := normalizeVersion(input); got != want {
			t.Errorf("normalizeVersion(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestSplitFlagsStrict(t *testing.T) {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	var asJSON bool
	var platform string
	fs.BoolVar(&asJSON, "json", false, "")
	fs.StringVar(&platform, "platform", "", "")

	flags, positional := splitFlags(fs, []string{"build", "v7.40", "--platform", "pc", "--json"}, false)
	if err := fs.Parse(flags); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !asJSON || platform != "pc" {
		t.Errorf("json = %v, platform = %q", asJSON, platform)
	}
	if want := []string{"build", "v7.40"}; !reflect.DeepEqual(positional, want) {
		t.Errorf("positional = %v, want %v", positional, want)
	}
}

func TestSplitFlagsLenientKeepsCommandFlags(t *testing.T) {
	root := flag.NewFlagSet("root", flag.ContinueOnError)
	var asJSON bool
	root.BoolVar(&asJSON, "json", false, "")

	flags, positional := splitFlags(root, []string{"builds", "--platform", "pc", "--json"}, true)
	if err := root.Parse(flags); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !asJSON {
		t.Error("expected --json to be parsed by the root")
	}
	if want := []string{"builds", "--platform", "pc"}; !reflect.DeepEqual(positional, want) {
		t.Errorf("positional = %v, want %v", positional, want)
	}
}

func TestPreferredBuild(t *testing.T) {
	got, ok := preferredBuild([]api.Build{
		{ID: "stub", Platform: "pc"},
		{ID: "real", Platform: "pc", FileSizeBytes: 100},
	})
	if !ok || got.ID != "real" {
		t.Errorf("preferredBuild = %+v, %v", got, ok)
	}

	if _, ok := preferredBuild([]api.Build{
		{ID: "a", Platform: "pc", FileSizeBytes: 1},
		{ID: "b", Platform: "pc", FileSizeBytes: 2},
	}); ok {
		t.Error("expected no preference between two complete builds")
	}
}

func TestRunBuildsJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/builds" {
			t.Errorf("path = %s", r.URL.Path)
		}
		io.WriteString(w, `{"data":[{"id":"b1","title":"v7.40","version":"v7.40","platform":"pc","type":"regular","tags":["Chapter 1"],"file_size_bytes":100,"availability":{"has_aes":true}}],"pagination":{"page":1,"per_page":1,"total_items":1,"total_pages":1,"has_more":false}}`)
	}))
	defer server.Close()

	var out, errOut bytes.Buffer
	code := Run("test", []string{"builds", "--base-url", server.URL, "--json", "--per-page", "1"}, strings.NewReader(""), &out, &errOut)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), `"version": "v7.40"`) {
		t.Errorf("output = %s", out.String())
	}
}

func TestRunRequiresPartnerKey(t *testing.T) {
	t.Setenv("FORTFORGE_API_KEY", "")

	var out, errOut bytes.Buffer
	code := Run("test", []string{"aes"}, strings.NewReader(""), &out, &errOut)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "partner API key") {
		t.Errorf("stderr = %s", errOut.String())
	}
}

func TestAllPagesParallelOrder(t *testing.T) {
	pageData := map[int][]string{
		1: {"a", "b"},
		2: {"c", "d"},
		3: {"e"},
	}
	fetch := func(spec pageSpec) (*api.ListResponse[string], error) {
		items := pageData[spec.Page]
		if spec.Page == 1 {
			return &api.ListResponse[string]{
				Data: items,
				Pagination: api.Pagination{
					Page:       1,
					PerPage:    2,
					TotalItems: 5,
					TotalPages: 3,
					HasMore:    true,
					NextCursor: strPtr("cursor-2"),
				},
			}, nil
		}
		return &api.ListResponse[string]{
			Data:       items,
			Pagination: api.Pagination{Page: spec.Page, PerPage: 2, HasMore: spec.Page < 3},
		}, nil
	}

	got, err := allPages(fetch, 2, 4, nil)
	if err != nil {
		t.Fatalf("allPages: %v", err)
	}
	want := []string{"a", "b", "c", "d", "e"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestAllPagesCursorFallback(t *testing.T) {
	fetchCalls := 0
	fetch := func(spec pageSpec) (*api.ListResponse[string], error) {
		fetchCalls++
		switch fetchCalls {
		case 1:
			return &api.ListResponse[string]{
				Data: []string{"a"},
				Pagination: api.Pagination{
					HasMore:    true,
					NextCursor: strPtr("next"),
				},
			}, nil
		case 2:
			if spec.Cursor != "next" {
				t.Errorf("cursor = %q, want next", spec.Cursor)
			}
			return &api.ListResponse[string]{
				Data:       []string{"b"},
				Pagination: api.Pagination{HasMore: false},
			}, nil
		}
		t.Fatalf("unexpected fetch call %d", fetchCalls)
		return nil, nil
	}

	got, err := allPages(fetch, 1, 1, nil)
	if err != nil {
		t.Fatalf("allPages: %v", err)
	}
	if !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("got %v", got)
	}
}

func strPtr(value string) *string {
	return &value
}

func TestRunCompactJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"data":[{"id":"b1","version":"v7.40"}],"pagination":{"has_more":false}}`)
	}))
	defer server.Close()

	var out, errOut bytes.Buffer
	code := Run("test", []string{"builds", "--base-url", server.URL, "--json", "--compact", "--per-page", "1"}, strings.NewReader(""), &out, &errOut)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut.String())
	}
	if strings.Contains(out.String(), "\n  ") {
		t.Errorf("expected compact JSON, got %s", out.String())
	}
	if !strings.Contains(out.String(), `"version":"v7.40"`) {
		t.Errorf("output = %s", out.String())
	}
}

func TestRunVerbose(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"data":[],"pagination":{"has_more":false}}`)
	}))
	defer server.Close()

	var out, errOut bytes.Buffer
	code := Run("test", []string{"builds", "--base-url", server.URL, "--json", "--verbose", "--per-page", "1"}, strings.NewReader(""), &out, &errOut)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut.String())
	}
	if !strings.Contains(errOut.String(), "debug:") {
		t.Errorf("stderr = %s", errOut.String())
	}
}

func TestCompletion(t *testing.T) {
	var out, errOut bytes.Buffer
	code := Run("test", []string{"completion", "bash"}, strings.NewReader(""), &out, &errOut)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "complete -F") {
		t.Errorf("output = %s", out.String())
	}

	var out2, errOut2 bytes.Buffer
	code = Run("test", []string{"completion", "zsh"}, strings.NewReader(""), &out2, &errOut2)
	if code != 0 || !strings.Contains(out2.String(), "compdef") {
		t.Fatalf("zsh completion failed: %d %s", code, errOut2.String())
	}
}

func BenchmarkPrintBuildsTable(b *testing.B) {
	builds := make([]api.Build, 100)
	for i := range builds {
		builds[i] = api.Build{ID: "id", Version: "v7.40", Platform: "pc", Type: "regular", Tags: []string{"Chapter 1"}, FileSizeBytes: 1024, DownloadCount: 5, Availability: api.Availability{HasAES: true}}
	}
	var buf bytes.Buffer
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		buf.Reset()
		printBuildsTable(&buf, builds)
	}
}

func BenchmarkHumanBytes(b *testing.B) {
	for i := 0; i < b.N; i++ {
		humanBytes(105226699)
	}
}

func BenchmarkBuildFilterQuery(b *testing.B) {
	f := filterFlags{search: "v7.40", chapter: "Chapter 1", platforms: multiFlag{"pc", "switch"}, page: 2, perPage: 50}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = f.filter()
	}
}

func TestSuggestCommand(t *testing.T) {
	commands := map[string]func([]string) error{
		"builds": nil,
		"build":  nil,
		"search": nil,
		"stats":  nil,
	}
	tests := map[string]string{
		"builts": "builds",
		"serach": "search",
		"stat":   "stats",
		"zzzzzz": "",
	}
	for input, want := range tests {
		if got := suggestCommand(input, commands); got != want {
			t.Errorf("suggestCommand(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestRunUnknownCommandSuggestion(t *testing.T) {
	var out, errOut bytes.Buffer
	code := Run("test", []string{"builts"}, strings.NewReader(""), &out, &errOut)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), `Did you mean "builds"?`) {
		t.Errorf("stderr = %s", errOut.String())
	}
}

func TestRunConsoleHelpForCommand(t *testing.T) {
	var out, errOut bytes.Buffer
	code := Run("test", []string{"console"}, strings.NewReader("help builds\nhelp console\nexit\n"), &out, &errOut)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "List builds from the public catalogue.") {
		t.Errorf("missing builds help in output: %s", out.String())
	}
	if !strings.Contains(out.String(), "Start the interactive console.") {
		t.Errorf("missing console help in output: %s", out.String())
	}
}

func TestRunConsoleSuggestion(t *testing.T) {
	var out, errOut bytes.Buffer
	code := Run("test", []string{"console"}, strings.NewReader("builts\nexit\n"), &out, &errOut)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut.String())
	}
	if !strings.Contains(errOut.String(), `did you mean "builds"?`) {
		t.Errorf("stderr = %s", errOut.String())
	}
}

func TestConsoleRejectsPositionalArgs(t *testing.T) {
	var out, errOut bytes.Buffer
	code := Run("test", []string{"console", "extra"}, strings.NewReader(""), &out, &errOut)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "usage: fortforge console") {
		t.Errorf("stderr = %s", errOut.String())
	}
}

func TestPrintErrorCanceled(t *testing.T) {
	var out, errOut bytes.Buffer
	app := &App{Out: &out, Err: &errOut}
	app.printError(fmt.Errorf("request failed: %w", context.Canceled))
	if got := errOut.String(); got != "fortforge: canceled\n" {
		t.Errorf("stderr = %q", got)
	}
}

func TestRunRootHelp(t *testing.T) {
	var out, errOut bytes.Buffer
	code := Run("test", []string{"--help"}, strings.NewReader(""), &out, &errOut)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "FortForge Builds API") {
		t.Errorf("output = %s", out.String())
	}
}

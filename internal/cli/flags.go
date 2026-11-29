package cli

import (
	"flag"
	"fmt"
	"strconv"
	"strings"

	"fortforge/internal/api"
)

// multiFlag accepts repeated and comma-separated values.
type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ",") }

func (m *multiFlag) Set(value string) error {
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			*m = append(*m, part)
		}
	}
	return nil
}

// optBool is a boolean flag that can also be explicitly set to false.
type optBool struct {
	set   bool
	value bool
}

func (o *optBool) String() string {
	if !o.set {
		return ""
	}
	return strconv.FormatBool(o.value)
}

func (o *optBool) Set(value string) error {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "1", "yes", "on":
		o.value = true
	case "false", "0", "no", "off":
		o.value = false
	default:
		return fmt.Errorf("want true or false, got %q", value)
	}
	o.set = true
	return nil
}

func (o *optBool) IsBoolFlag() bool { return true }

// splitFlags separates flags from positional arguments so flags can appear
// before or after positional values. In lenient mode unknown flags are left
// with the positional arguments so the root parser can pass them on to the
// selected command.
func splitFlags(fs *flag.FlagSet, args []string, lenient bool) (flags, positional []string) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if len(arg) > 1 && arg[0] == '-' {
			name := strings.TrimLeft(arg, "-")
			if index := strings.IndexByte(name, '='); index >= 0 {
				name = name[:index]
			}
			f := fs.Lookup(name)
			if f == nil {
				if lenient {
					positional = append(positional, arg)
				} else {
					flags = append(flags, arg)
				}
				continue
			}
			flags = append(flags, arg)
			if strings.Contains(arg, "=") {
				continue
			}
			if boolFlag, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && boolFlag.IsBoolFlag() {
				continue
			}
			if i+1 < len(args) {
				flags = append(flags, args[i+1])
				i++
			}
		} else {
			positional = append(positional, arg)
		}
	}
	return flags, positional
}

type filterFlags struct {
	search  string
	chapter string
	season  string
	typ     string
	sort    string
	cursor  string

	releaseFrom  string
	releaseTo    string
	updatedSince string

	platforms multiFlag
	tagAny    multiFlag
	tagAll    multiFlag

	hasAES      optBool
	hasMappings optBool
	hasUEFN     optBool

	page        int
	perPage     int
	limit       int
	concurrency int
	all         bool
}

func (f *filterFlags) register(fs *flag.FlagSet, paging, sorting bool) {
	fs.StringVar(&f.search, "search", "", "search text")
	fs.StringVar(&f.search, "s", "", "search text (shorthand)")
	fs.StringVar(&f.chapter, "chapter", "", `exact chapter, e.g. "Chapter 1"`)
	fs.StringVar(&f.season, "season", "", `exact season, e.g. "Season 7"`)
	fs.Var(&f.platforms, "platform", "platform: pc, ios, xbox, android, macos, ps5, switch (repeatable or comma-separated)")
	fs.Var(&f.platforms, "p", "platform (shorthand)")
	fs.StringVar(&f.typ, "type", "", "regular or uefn")
	fs.Var(&f.tagAny, "tag-any", "require at least one tag (repeatable)")
	fs.Var(&f.tagAll, "tag-all", "require every tag (repeatable)")
	fs.Var(&f.hasAES, "has-aes", "has AES keys (true or false)")
	fs.Var(&f.hasMappings, "has-mappings", "has mappings (true or false)")
	fs.Var(&f.hasUEFN, "has-uefn", "has a UEFN download (true or false)")
	fs.StringVar(&f.releaseFrom, "release-from", "", "released on or after YYYY-MM-DD")
	fs.StringVar(&f.releaseTo, "release-to", "", "released on or before YYYY-MM-DD")
	fs.StringVar(&f.updatedSince, "updated-since", "", "changed after an ISO timestamp")

	if sorting {
		fs.StringVar(&f.sort, "sort", "", "newest, oldest, popular or alphabetical")
	}
	if paging {
		fs.IntVar(&f.page, "page", 0, "page number, from 1")
		fs.IntVar(&f.perPage, "per-page", 0, "items per page")
		fs.IntVar(&f.perPage, "n", 0, "items per page (shorthand)")
		fs.StringVar(&f.cursor, "cursor", "", "next_cursor from a previous response")
		fs.IntVar(&f.limit, "limit", 0, "items per page when paging with a cursor")
		fs.IntVar(&f.concurrency, "concurrency", 4, "parallel page requests for --all (1-16)")
		fs.BoolVar(&f.all, "all", false, "fetch every page")
	}
}

func (f *filterFlags) filter() api.BuildFilter {
	bf := api.BuildFilter{
		Search:         strings.TrimSpace(f.search),
		Chapter:        strings.TrimSpace(f.chapter),
		Season:         strings.TrimSpace(f.season),
		Platforms:      []string(f.platforms),
		Type:           strings.TrimSpace(f.typ),
		RequireAnyTags: []string(f.tagAny),
		RequireAllTags: []string(f.tagAll),
		ReleaseFrom:    strings.TrimSpace(f.releaseFrom),
		ReleaseTo:      strings.TrimSpace(f.releaseTo),
		UpdatedSince:   strings.TrimSpace(f.updatedSince),
		Sort:           strings.TrimSpace(f.sort),
		Page:           f.page,
		PerPage:        f.perPage,
		Cursor:         strings.TrimSpace(f.cursor),
		Limit:          f.limit,
	}
	if f.hasAES.set {
		value := f.hasAES.value
		bf.HasAES = &value
	}
	if f.hasMappings.set {
		value := f.hasMappings.value
		bf.HasMappings = &value
	}
	if f.hasUEFN.set {
		value := f.hasUEFN.value
		bf.HasUEFN = &value
	}
	return bf
}

func (f *filterFlags) pageSize(fallback int) int {
	if f.limit > 0 {
		return f.limit
	}
	if f.perPage > 0 {
		return f.perPage
	}
	return fallback
}

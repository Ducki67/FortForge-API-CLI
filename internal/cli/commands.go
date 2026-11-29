package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"fortforge/internal/api"
)

const maxAllItems = 50000

func (a *App) cmdBuilds(args []string) error {
	fs := a.newFlagSet("builds")
	var filters filterFlags
	filters.register(fs, true, true)
	fs.Usage = func() {
		a.usage(fs, "builds [query] [flags]", "List builds from the public catalogue.")
	}

	positional, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	if filters.search == "" && len(positional) > 0 {
		filters.search = strings.Join(positional, " ")
	}

	base := filters.filter()
	client := a.client()
	ctx := context.Background()
	pageSize := min(filters.pageSize(100), 100)

	if filters.all {
		builds, err := allPages(func(spec pageSpec) (*api.ListResponse[api.Build], error) {
			f := base
			f.Page, f.PerPage = spec.Page, spec.PerPage
			f.Cursor, f.Limit = spec.Cursor, spec.Limit
			return client.ListBuilds(ctx, f)
		}, pageSize, filters.concurrency, func() {
			fmt.Fprintf(a.Err, "warning: stopped at the %s item limit\n", humanInt(maxAllItems))
		})
		if err != nil {
			return err
		}
		if a.JSON {
			return a.printJSON(map[string]any{"data": builds})
		}
		printBuildsTable(a.Out, builds)
		fmt.Fprintf(a.Out, "\n%s builds\n", humanInt(int64(len(builds))))
		return nil
	}

	response, err := client.ListBuilds(ctx, base)
	if err != nil {
		return err
	}
	if a.JSON {
		return a.printJSON(response)
	}
	printBuildsTable(a.Out, response.Data)
	printPageFooter(a.Out, len(response.Data), response.Pagination)
	return nil
}

func (a *App) cmdSearch(args []string) error {
	fs := a.newFlagSet("search")
	var filters filterFlags
	filters.register(fs, true, true)
	fs.Usage = func() {
		a.usage(fs, "search <query> [flags]", "Search builds using the JSON search endpoint.")
	}

	positional, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	if filters.search == "" && len(positional) > 0 {
		filters.search = strings.Join(positional, " ")
	}
	if strings.TrimSpace(filters.search) == "" {
		return errors.New("usage: fortforge search <query> [flags]")
	}

	base := filters.filter()
	client := a.client()
	ctx := context.Background()
	pageSize := min(filters.pageSize(100), 100)

	if filters.all {
		builds, err := allPages(func(spec pageSpec) (*api.ListResponse[api.Build], error) {
			f := base
			f.Page, f.PerPage = spec.Page, spec.PerPage
			f.Cursor, f.Limit = spec.Cursor, spec.Limit
			return client.SearchBuilds(ctx, f)
		}, pageSize, filters.concurrency, func() {
			fmt.Fprintf(a.Err, "warning: stopped at the %s item limit\n", humanInt(maxAllItems))
		})
		if err != nil {
			return err
		}
		if a.JSON {
			return a.printJSON(map[string]any{"data": builds})
		}
		printBuildsTable(a.Out, builds)
		fmt.Fprintf(a.Out, "\n%s builds\n", humanInt(int64(len(builds))))
		return nil
	}

	response, err := client.SearchBuilds(ctx, base)
	if err != nil {
		return err
	}
	if a.JSON {
		return a.printJSON(response)
	}
	printBuildsTable(a.Out, response.Data)
	printPageFooter(a.Out, len(response.Data), response.Pagination)
	return nil
}

func (a *App) cmdBuild(args []string) error {
	fs := a.newFlagSet("build")
	var platforms multiFlag
	var full, inactive bool
	fs.Var(&platforms, "platform", "platform used to disambiguate a version")
	fs.Var(&platforms, "p", "platform (shorthand)")
	fs.BoolVar(&full, "full", false, "use the partner full build endpoint")
	fs.BoolVar(&inactive, "inactive", false, "allow hidden builds (needs builds:read:inactive)")
	fs.Usage = func() {
		a.usage(fs, "build <id|version> [flags]", "Show one build. Pass --full for partner technical data.")
	}

	positional, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	if len(positional) != 1 {
		return errors.New("usage: fortforge build <id|version> [flags]")
	}
	if inactive && !full {
		return errors.New("--inactive requires --full")
	}
	if full {
		if err := a.requireKey(); err != nil {
			return err
		}
	}

	client := a.client()
	ctx := context.Background()

	// Full build records can be fetched directly by ID, including hidden builds.
	if full && isUUID(positional[0]) {
		fullBuild, err := client.GetFullBuild(ctx, strings.TrimSpace(positional[0]), inactive)
		if err != nil {
			return err
		}
		if a.JSON {
			return a.printJSON(fullBuild)
		}
		printFullBuildDetail(a.Out, fullBuild)
		return nil
	}

	build, err := a.resolveBuild(ctx, client, positional[0], platforms)
	if err != nil {
		return err
	}

	if full {
		fullBuild, err := client.GetFullBuild(ctx, build.ID, inactive)
		if err != nil {
			return err
		}
		if a.JSON {
			return a.printJSON(fullBuild)
		}
		printFullBuildDetail(a.Out, fullBuild)
		return nil
	}

	if a.JSON {
		return a.printJSON(build)
	}
	printBuildDetail(a.Out, build)
	return nil
}

func (a *App) cmdDownload(args []string) error {
	fs := a.newFlagSet("download")
	var platforms multiFlag
	var direct, open bool
	fs.Var(&platforms, "platform", "platform used to disambiguate a version")
	fs.Var(&platforms, "p", "platform (shorthand)")
	fs.BoolVar(&direct, "direct", false, "use the partner direct download endpoint")
	fs.BoolVar(&open, "open", false, "open the link in a browser")
	fs.Usage = func() {
		a.usage(fs, "download <id|version> [flags]", "Resolve a download link. The URL is printed to stdout.")
	}

	positional, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	if len(positional) != 1 {
		return errors.New("usage: fortforge download <id|version> [flags]")
	}
	if direct {
		if err := a.requireKey(); err != nil {
			return err
		}
	}

	client := a.client()
	ctx := context.Background()
	id := strings.TrimSpace(positional[0])
	if !isUUID(id) {
		build, err := a.resolveBuild(ctx, client, id, platforms)
		if err != nil {
			return err
		}
		id = build.ID
	}

	if direct {
		link, err := client.PartnerDownload(ctx, id)
		if err != nil {
			return err
		}
		return a.outputLink(link.URL, link, open)
	}

	link, err := client.GetDownload(ctx, id)
	if err != nil {
		return err
	}
	return a.outputLink(link.URL, link, open)
}

func (a *App) outputLink(linkURL string, payload any, open bool) error {
	if a.JSON {
		if err := a.printJSON(payload); err != nil {
			return err
		}
	} else {
		fmt.Fprintln(a.Out, linkURL)
	}
	if open {
		if err := openURL(linkURL); err != nil {
			fmt.Fprintf(a.Err, "warning: could not open browser: %v\n", err)
		}
	}
	return nil
}

func (a *App) cmdTags(args []string) error {
	fs := a.newFlagSet("tags")
	var filters filterFlags
	filters.register(fs, false, false)
	fs.Usage = func() {
		a.usage(fs, "tags [query] [flags]", "List tags and how many builds have each one.")
	}

	positional, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	if filters.search == "" && len(positional) > 0 {
		filters.search = strings.Join(positional, " ")
	}

	response, err := a.client().ListTags(context.Background(), filters.filter())
	if err != nil {
		return err
	}
	if a.JSON {
		return a.printJSON(response)
	}
	printTagsTable(a.Out, response.Data)
	return nil
}

func (a *App) cmdStats(args []string) error {
	fs := a.newFlagSet("stats")
	var filters filterFlags
	filters.register(fs, false, false)
	fs.Usage = func() {
		a.usage(fs, "stats [query] [flags]", "Show catalogue statistics, optionally filtered.")
	}

	positional, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	if filters.search == "" && len(positional) > 0 {
		filters.search = strings.Join(positional, " ")
	}

	stats, err := a.client().Stats(context.Background(), filters.filter())
	if err != nil {
		return err
	}
	if a.JSON {
		return a.printJSON(stats)
	}
	printStats(a.Out, stats)
	return nil
}

func (a *App) cmdArchive(args []string) error {
	fs := a.newFlagSet("archive")
	var queryText, sortBy, direction, cursor string
	var limit int
	var refresh, all bool
	fs.StringVar(&queryText, "q", "", "words that must appear in the file name")
	fs.StringVar(&queryText, "query", "", "words that must appear in the file name")
	fs.StringVar(&sortBy, "sort", "", "name, size or modified")
	fs.StringVar(&direction, "dir", "", "asc or desc")
	fs.IntVar(&limit, "limit", 0, "files per page (1-200)")
	fs.StringVar(&cursor, "cursor", "", "nextCursor from a previous response")
	fs.BoolVar(&refresh, "refresh", false, "ask for a fresh storage listing")
	fs.BoolVar(&all, "all", false, "fetch every page")
	fs.Usage = func() {
		a.usage(fs, "archive [query] [flags]", "List files in the FortForge build archive storage.")
	}

	positional, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	if queryText == "" && len(positional) > 0 {
		queryText = strings.Join(positional, " ")
	}

	query := api.ArchiveQuery{
		Q:       queryText,
		Sort:    sortBy,
		Dir:     direction,
		Limit:   limit,
		Cursor:  cursor,
		Refresh: refresh,
	}
	client := a.client()
	ctx := context.Background()

	if all {
		files, last, err := a.allArchive(ctx, client, query)
		if err != nil {
			return err
		}
		if a.JSON {
			return a.printJSON(map[string]any{
				"files":   files,
				"total":   last.Total,
				"overall": last.Overall,
			})
		}
		printArchiveTable(a.Out, files)
		a.printArchiveFooter(len(files), last)
		return nil
	}

	response, err := client.ListArchive(ctx, query)
	if err != nil {
		return err
	}
	if a.JSON {
		return a.printJSON(response)
	}
	printArchiveTable(a.Out, response.Files)
	a.printArchiveFooter(len(response.Files), response)
	return nil
}

func (a *App) allArchive(ctx context.Context, client *api.Client, query api.ArchiveQuery) ([]api.ArchiveFile, *api.ArchiveResponse, error) {
	if query.Limit <= 0 {
		query.Limit = 100
	}
	if query.Limit > 200 {
		query.Limit = 200
	}
	query.Cursor = ""

	files := []api.ArchiveFile{}
	var last *api.ArchiveResponse
	for {
		response, err := client.ListArchive(ctx, query)
		if err != nil {
			return nil, nil, err
		}
		last = response
		files = append(files, response.Files...)
		query.Refresh = false
		if len(files) >= maxAllItems {
			fmt.Fprintf(a.Err, "warning: stopped after %s files\n", humanInt(maxAllItems))
			break
		}
		if response.NextCursor == nil || *response.NextCursor == "" || len(response.Files) == 0 {
			break
		}
		query.Cursor = *response.NextCursor
	}
	return files, last, nil
}

func (a *App) printArchiveFooter(shown int, response *api.ArchiveResponse) {
	fmt.Fprintf(a.Out, "\n%s of %s matching files (%s overall)\n",
		humanInt(int64(shown)), humanInt(int64(response.Total)), humanInt(int64(response.Overall)))
	if response.Partial {
		fmt.Fprintln(a.Err, "warning: some archive folders could not be read")
	}
	if response.Stale {
		fmt.Fprintln(a.Err, "warning: storage was unreachable; showing the last good listing")
	}
}

func (a *App) cmdMeta(args []string) error {
	fs := a.newFlagSet("meta")
	fs.Usage = func() {
		a.usage(fs, "meta", "Show the API capabilities document.")
	}
	positional, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	if len(positional) > 0 {
		return errors.New("usage: fortforge meta")
	}
	meta, err := a.client().Meta(context.Background())
	if err != nil {
		return err
	}
	return a.printJSON(meta)
}

func (a *App) cmdOpenAPI(args []string) error {
	fs := a.newFlagSet("openapi")
	fs.Usage = func() {
		a.usage(fs, "openapi", "Show the OpenAPI 3.1 description.")
	}
	positional, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	if len(positional) > 0 {
		return errors.New("usage: fortforge openapi")
	}
	document, err := a.client().OpenAPI(context.Background())
	if err != nil {
		return err
	}
	return a.printJSON(document)
}

func (a *App) cmdShop(args []string) error {
	fs := a.newFlagSet("shop")
	fs.Usage = func() {
		a.usage(fs, "shop [YYYY-MM-DD|health]", "Show the item shop as JSON. Defaults to the current shop; \"health\" checks the service.")
	}
	positional, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	if len(positional) > 1 {
		return errors.New("usage: fortforge shop [YYYY-MM-DD|health]")
	}

	client := a.client()
	ctx := context.Background()
	if len(positional) == 1 {
		shop, err := client.Shop(ctx, positional[0])
		if err != nil {
			return err
		}
		return a.printJSON(shop)
	}
	shop, err := client.CurrentShop(ctx)
	if err != nil {
		return err
	}
	return a.printJSON(shop)
}

func (a *App) cmdVersion(args []string) error {
	fs := a.newFlagSet("version")
	fs.Usage = func() {
		a.usage(fs, "version", "Print the CLI version.")
	}
	positional, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	if len(positional) > 0 {
		return errors.New("usage: fortforge version")
	}
	fmt.Fprintf(a.Out, "fortforge %s\n", a.Version)
	return nil
}

type pageSpec struct {
	Page    int
	PerPage int
	Cursor  string
	Limit   int
}

// allPages fetches every page of a list endpoint. When the API reports a page
// count and concurrency is greater than one, it fetches pages in parallel and
// keeps the results in page order. Otherwise it follows next_cursor.
func allPages[T any](fetch func(pageSpec) (*api.ListResponse[T], error), perPage, concurrency int, onLimit func()) ([]T, error) {
	if perPage <= 0 {
		perPage = 100
	}
	if concurrency < 1 {
		concurrency = 1
	}
	if concurrency > 16 {
		concurrency = 16
	}

	first, err := fetch(pageSpec{Page: 1, PerPage: perPage})
	if err != nil {
		return nil, err
	}
	capacity := first.Pagination.TotalItems
	if capacity < len(first.Data) {
		capacity = len(first.Data)
	}
	if capacity > maxAllItems {
		capacity = maxAllItems
	}
	items := make([]T, 0, capacity)
	items = append(items, first.Data...)
	if len(items) >= maxAllItems {
		items = items[:maxAllItems]
		if onLimit != nil {
			onLimit()
		}
		return items, nil
	}
	if !first.Pagination.HasMore {
		return items, nil
	}

	if concurrency > 1 && first.Pagination.TotalPages > 1 {
		totalPages := first.Pagination.TotalPages
		maxPages := (maxAllItems + perPage - 1) / perPage
		limited := totalPages > maxPages
		if limited {
			totalPages = maxPages
		}
		if totalPages > 1 {
			type result struct {
				page     int
				response *api.ListResponse[T]
				err      error
			}
			pages := make(chan int)
			results := make(chan result, totalPages-1)
			var wg sync.WaitGroup
			workers := min(concurrency, totalPages-1)
			for i := 0; i < workers; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for page := range pages {
						response, err := fetch(pageSpec{Page: page, PerPage: perPage})
						results <- result{page: page, response: response, err: err}
					}
				}()
			}
			go func() {
				for page := 2; page <= totalPages; page++ {
					pages <- page
				}
				close(pages)
				wg.Wait()
				close(results)
			}()

			ordered := make([]*api.ListResponse[T], totalPages-1)
			var firstErr error
			for result := range results {
				if result.err != nil {
					if firstErr == nil {
						firstErr = result.err
					}
					continue
				}
				ordered[result.page-2] = result.response
			}
			if firstErr != nil {
				return nil, firstErr
			}
			for _, response := range ordered {
				if response != nil {
					items = append(items, response.Data...)
				}
			}
			if limited || len(items) >= maxAllItems {
				if len(items) > maxAllItems {
					items = items[:maxAllItems]
				}
				if onLimit != nil {
					onLimit()
				}
			}
			return items, nil
		}
	}

	cursor := ""
	if first.Pagination.NextCursor != nil {
		cursor = *first.Pagination.NextCursor
	}
	for cursor != "" && len(items) < maxAllItems {
		response, err := fetch(pageSpec{Cursor: cursor, Limit: perPage})
		if err != nil {
			return nil, err
		}
		items = append(items, response.Data...)
		if len(response.Data) == 0 || !response.Pagination.HasMore {
			break
		}
		if response.Pagination.NextCursor == nil || *response.Pagination.NextCursor == "" {
			break
		}
		cursor = *response.Pagination.NextCursor
	}
	if len(items) >= maxAllItems {
		if len(items) > maxAllItems {
			items = items[:maxAllItems]
		}
		if onLimit != nil {
			onLimit()
		}
	}
	return items, nil
}

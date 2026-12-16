package cli

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"fortforge/internal/api"
)

func (a *App) cmdAES(args []string) error {
	fs := a.newFlagSet("aes")
	var filters filterFlags
	filters.register(fs, true, true)
	fs.Usage = func() {
		a.usage(fs, "aes [id|version] [flags]", "List AES records, or show one build's keys (partner only).")
	}

	positional, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	if len(positional) > 1 {
		return errors.New("usage: fortforge aes [id|version] [flags]")
	}
	if err := a.requireKey(); err != nil {
		return err
	}

	client := a.client()
	ctx := context.Background()

	if len(positional) == 1 {
		id := strings.TrimSpace(positional[0])
		if !isUUID(id) {
			build, err := a.resolveBuild(ctx, client, id, filters.platforms)
			if err != nil {
				return err
			}
			id = build.ID
		}
		record, err := client.GetAES(ctx, id)
		if err != nil {
			return err
		}
		if a.JSON {
			return a.printJSON(record)
		}
		printAESDetail(a.Out, record)
		return nil
	}

	base := filters.filter()
	pageSize := min(filters.pageSize(100), 500)
	return listPaged(a, base, filters.all, pageSize, filters.concurrency, func(f api.BuildFilter) (*api.ListResponse[api.AESRecord], error) {
		return client.ListAES(ctx, f)
	}, printAESTable, "AES records")
}

func (a *App) cmdFullBuilds(args []string) error {
	fs := a.newFlagSet("full")
	var filters filterFlags
	filters.register(fs, true, true)
	var inactive bool
	fs.BoolVar(&inactive, "inactive", false, "include hidden builds (needs builds:read:inactive)")
	fs.Usage = func() {
		a.usage(fs, "full [query] [flags]", "List full partner build records with technical details.")
	}

	positional, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	if filters.search == "" && len(positional) > 0 {
		filters.search = strings.Join(positional, " ")
	}
	if err := a.requireKey(); err != nil {
		return err
	}

	base := filters.filter()
	if inactive {
		base.IncludeInactive = &inactive
	}
	client := a.client()
	ctx := context.Background()
	pageSize := min(filters.pageSize(100), 500)

	return listPaged(a, base, filters.all, pageSize, filters.concurrency, func(f api.BuildFilter) (*api.ListResponse[api.FullBuild], error) {
		return client.ListFullBuilds(ctx, f)
	}, printFullBuildsTable, "full builds")
}

func (a *App) cmdChanges(args []string) error {
	fs := a.newFlagSet("changes")
	var cursor int64
	var limit int
	var all bool
	fs.Int64Var(&cursor, "cursor", 0, "start after this sequence_id")
	fs.IntVar(&limit, "limit", 100, "changes per page (1-500)")
	fs.BoolVar(&all, "all", false, "fetch every page")
	fs.Usage = func() {
		a.usage(fs, "changes [flags]", "Read the partner change feed, oldest first.")
	}

	positional, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	if len(positional) > 0 {
		return errors.New("usage: fortforge changes [flags]")
	}
	if err := a.requireKey(); err != nil {
		return err
	}

	client := a.client()
	ctx := context.Background()

	if all {
		events, watermark, err := a.allChanges(ctx, client, cursor, limit)
		if err != nil {
			return err
		}
		if a.JSON {
			return a.printJSON(map[string]any{"data": events})
		}
		printChangesTable(a.Out, events)
		fmt.Fprintf(a.Out, "\n%s events", humanInt(int64(len(events))))
		if watermark != "" {
			fmt.Fprintf(a.Out, " - watermark %s", watermark)
		}
		fmt.Fprintln(a.Out)
		return nil
	}

	response, err := client.Changes(ctx, strconv.FormatInt(cursor, 10), limit)
	if err != nil {
		return err
	}
	if a.JSON {
		return a.printJSON(response)
	}
	printChangesTable(a.Out, response.Data)
	fmt.Fprintln(a.Out)
	fmt.Fprintf(a.Out, "%s events", humanInt(int64(len(response.Data))))
	if response.Pagination.Watermark != "" {
		fmt.Fprintf(a.Out, " - watermark %s", response.Pagination.Watermark)
	}
	if response.Pagination.HasMore {
		fmt.Fprint(a.Out, " - more available (use --all)")
	}
	fmt.Fprintln(a.Out)
	return nil
}

func (a *App) allChanges(ctx context.Context, client *api.Client, start int64, limit int) ([]api.ChangeEvent, string, error) {
	if limit > 500 {
		limit = 500
	}
	events := []api.ChangeEvent{}
	cursor := strconv.FormatInt(start, 10)
	watermark := ""
	for {
		response, err := client.Changes(ctx, cursor, limit)
		if err != nil {
			return nil, "", err
		}
		events = append(events, response.Data...)
		watermark = response.Pagination.Watermark
		if len(events) >= maxAllItems {
			fmt.Fprintf(a.Err, "warning: stopped after %s events\n", humanInt(maxAllItems))
			break
		}
		if !response.Pagination.HasMore || response.Pagination.NextCursor == "" || len(response.Data) == 0 {
			break
		}
		cursor = response.Pagination.NextCursor
	}
	return events, watermark, nil
}

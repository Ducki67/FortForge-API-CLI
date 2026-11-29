package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"fortforge/internal/api"
)

func (a *App) printJSON(value any) error {
	encoder := json.NewEncoder(a.Out)
	if !a.Compact {
		encoder.SetIndent("", "  ")
	}
	encoder.SetEscapeHTML(false)
	return encoder.Encode(value)
}

func printTable(w io.Writer, headers []string, rows [][]string) {
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, strings.Join(headers, "\t"))
	for _, row := range rows {
		cells := make([]string, len(row))
		for i, cell := range row {
			cells[i] = cleanCell(cell)
		}
		fmt.Fprintln(tw, strings.Join(cells, "\t"))
	}
	tw.Flush()
}

func printKV(w io.Writer, title string, pairs [][2]string) {
	fmt.Fprintln(w, title)
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	for _, pair := range pairs {
		fmt.Fprintf(tw, "  %s\t%s\n", pair[0], cleanCell(pair[1]))
	}
	tw.Flush()
}

func cleanCell(value string) string {
	value = strings.ReplaceAll(value, "\t", " ")
	value = strings.ReplaceAll(value, "\r", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	return value
}

func printBuildsTable(w io.Writer, builds []api.Build) {
	if len(builds) == 0 {
		fmt.Fprintln(w, "No builds found.")
		return
	}
	rows := make([][]string, 0, len(builds))
	for _, b := range builds {
		rows = append(rows, []string{
			b.ID,
			b.Version,
			b.Platform,
			b.Type,
			joinOrDash(b.Tags),
			humanBytes(b.FileSizeBytes),
			humanInt(b.DownloadCount),
			deref(b.ReleaseDate),
			yesNo(b.Availability.HasAES),
			yesNo(b.Availability.HasMappings),
			yesNo(b.Availability.HasUEFN),
		})
	}
	printTable(w, []string{"ID", "VERSION", "PLATFORM", "TYPE", "TAGS", "SIZE", "DOWNLOADS", "RELEASED", "AES", "MAPS", "UEFN"}, rows)
}

func printFullBuildsTable(w io.Writer, builds []api.FullBuild) {
	if len(builds) == 0 {
		fmt.Fprintln(w, "No builds found.")
		return
	}
	rows := make([][]string, 0, len(builds))
	for _, b := range builds {
		rows = append(rows, []string{
			b.ID,
			b.Version,
			b.Platform,
			joinOrDash(b.Tags),
			deref(b.EngineVersion),
			deref(b.CLNumber),
			humanBytes(b.FileSizeBytes),
			humanInt(b.DownloadCount),
			deref(b.ReleaseDate),
			yesNo(b.Availability.HasAES),
			yesNo(b.Availability.HasMappings),
			yesNo(b.Availability.HasUEFN),
		})
	}
	printTable(w, []string{"ID", "VERSION", "PLATFORM", "TAGS", "ENGINE", "CL", "SIZE", "DOWNLOADS", "RELEASED", "AES", "MAPS", "UEFN"}, rows)
}

func printBuildDetail(w io.Writer, build *api.Build) {
	printKV(w, "Build", buildKVs(build))
	fmt.Fprintln(w)
	printKV(w, "Availability", availabilityKVs(build.Availability))
}

func printFullBuildDetail(w io.Writer, build *api.FullBuild) {
	printKV(w, "Build", buildKVs(&build.Build))
	fmt.Fprintln(w)
	printKV(w, "Technical", [][2]string{
		{"Engine", deref(build.EngineVersion)},
		{"CL number", deref(build.CLNumber)},
		{"Download source", deref(build.DownloadSource)},
		{"Mappings source", deref(build.MappingsSource)},
		{"UEFN source", deref(build.UEFNSource)},
		{"Credits", deref(build.Credits)},
		{"Live event", yesNo(build.HasLiveEvent)},
		{"HD textures", yesNo(build.HasHDTextures)},
		{"Active", yesNo(build.IsActive)},
	})
	fmt.Fprintln(w)
	printKV(w, "Availability", availabilityKVs(build.Availability))
	fmt.Fprintln(w)
	printKV(w, "Activity", [][2]string{
		{"Build downloads", humanInt(build.BuildDownloadCount)},
		{"Mappings downloads", humanInt(build.MappingsDownloadCount)},
		{"UEFN downloads", humanInt(build.UEFNDownloadCount)},
		{"Last downloaded", deref(build.LastDownloadedAt)},
		{"Display order", strconv.Itoa(build.DisplayOrder)},
	})
}

func buildKVs(build *api.Build) [][2]string {
	pairs := [][2]string{
		{"ID", build.ID},
		{"Version", build.Version},
		{"Title", build.Title},
		{"Platform", build.Platform},
		{"Type", build.Type},
		{"Tags", joinOrDash(build.Tags)},
		{"Released", deref(build.ReleaseDate)},
		{"Size", humanBytes(build.FileSizeBytes)},
		{"UEFN size", humanBytes(build.UEFNSizeBytes)},
		{"Downloads", humanInt(build.DownloadCount)},
		{"Created", formatTime(build.CreatedAt)},
		{"Updated", formatTime(build.UpdatedAt)},
	}
	if build.Author != "" {
		pairs = append(pairs, [2]string{"Author", build.Author})
	}
	if build.ThumbnailURL != "" {
		pairs = append(pairs, [2]string{"Thumbnail", build.ThumbnailURL})
	}
	if build.DownloadURL != "" {
		pairs = append(pairs, [2]string{"Download", build.DownloadURL})
	}
	return pairs
}

func availabilityKVs(availability api.Availability) [][2]string {
	return [][2]string{
		{"AES", yesNo(availability.HasAES)},
		{"Mappings", yesNo(availability.HasMappings)},
		{"UEFN", yesNo(availability.HasUEFN)},
		{"Link", onlineOffline(availability.LinkOffline)},
	}
}

func printTagsTable(w io.Writer, tags []api.Tag) {
	if len(tags) == 0 {
		fmt.Fprintln(w, "No tags found.")
		return
	}
	rows := make([][]string, 0, len(tags))
	for _, tag := range tags {
		rows = append(rows, []string{tag.Tag, humanInt(int64(tag.Count))})
	}
	printTable(w, []string{"TAG", "BUILDS"}, rows)
}

func printStats(w io.Writer, stats *api.Stats) {
	printKV(w, "Catalogue", [][2]string{
		{"Builds", humanInt(int64(stats.TotalBuilds))},
		{"Chapters", humanInt(int64(stats.TotalChapters))},
		{"Seasons", humanInt(int64(stats.TotalSeasons))},
		{"UEFN builds", humanInt(int64(stats.TotalUEFNBuilds))},
		{"Downloads", humanInt(stats.TotalDownloads)},
	})
	fmt.Fprintln(w)
	printKV(w, "Downloads by type", [][2]string{
		{"Builds", humanInt(stats.TotalBuildDownloads)},
		{"Mappings", humanInt(stats.TotalMappingsDownloads)},
		{"UEFN", humanInt(stats.TotalUEFNDownloads)},
	})
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Builds by platform")
	if len(stats.Platforms) == 0 {
		fmt.Fprintln(w, "  none")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	seen := map[string]bool{}
	for _, platform := range []string{"pc", "ios", "xbox", "android", "macos", "ps5", "switch"} {
		if count, ok := stats.Platforms[platform]; ok {
			fmt.Fprintf(tw, "  %s\t%s\n", platform, humanInt(int64(count)))
			seen[platform] = true
		}
	}
	var extra []string
	for platform := range stats.Platforms {
		if !seen[platform] {
			extra = append(extra, platform)
		}
	}
	sort.Strings(extra)
	for _, platform := range extra {
		fmt.Fprintf(tw, "  %s\t%s\n", platform, humanInt(int64(stats.Platforms[platform])))
	}
	tw.Flush()
}

func printArchiveTable(w io.Writer, files []api.ArchiveFile) {
	if len(files) == 0 {
		fmt.Fprintln(w, "No archive files found.")
		return
	}
	rows := make([][]string, 0, len(files))
	for _, file := range files {
		rows = append(rows, []string{
			file.Name,
			humanBytes(file.Size),
			formatTime(deref(file.Modified)),
			deref(file.Build),
		})
	}
	printTable(w, []string{"NAME", "SIZE", "MODIFIED", "BUILD"}, rows)
}

func printAESTable(w io.Writer, records []api.AESRecord) {
	if len(records) == 0 {
		fmt.Fprintln(w, "No AES records found.")
		return
	}
	rows := make([][]string, 0, len(records))
	for _, record := range records {
		rows = append(rows, []string{
			record.ID,
			record.Version,
			deref(record.Chapter),
			deref(record.Season),
			deref(record.AESKeyMain),
			humanInt(int64(len(record.AESKeysDynamic))),
		})
	}
	printTable(w, []string{"ID", "VERSION", "CHAPTER", "SEASON", "MAIN KEY", "DYNAMIC"}, rows)
}

func printAESDetail(w io.Writer, record *api.AESRecord) {
	printKV(w, "AES record", [][2]string{
		{"ID", record.ID},
		{"Version", record.Version},
		{"Title", record.Title},
		{"Chapter", deref(record.Chapter)},
		{"Season", deref(record.Season)},
		{"Main key", deref(record.AESKeyMain)},
		{"Updated", formatTime(record.UpdatedAt)},
	})
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Dynamic keys")
	if len(record.AESKeysDynamic) == 0 {
		fmt.Fprintln(w, "  none")
		return
	}
	rows := make([][]string, 0, len(record.AESKeysDynamic))
	for _, key := range record.AESKeysDynamic {
		rows = append(rows, []string{key.Pakchunk, key.Key})
	}
	printTable(w, []string{"PAKCHUNK", "KEY"}, rows)
}

func printChangesTable(w io.Writer, events []api.ChangeEvent) {
	if len(events) == 0 {
		fmt.Fprintln(w, "No changes found.")
		return
	}
	rows := make([][]string, 0, len(events))
	for _, event := range events {
		rows = append(rows, []string{
			humanInt(event.SequenceID),
			event.Operation,
			orDash(event.Payload.BuildVersion),
			deref(event.Payload.Chapter),
			deref(event.Payload.Season),
			formatTime(event.ChangedAt),
			event.BuildID,
		})
	}
	printTable(w, []string{"SEQ", "OPERATION", "VERSION", "CHAPTER", "SEASON", "CHANGED AT", "BUILD ID"}, rows)
}

func printPageFooter(w io.Writer, shown int, pagination api.Pagination) {
	fmt.Fprintln(w)
	if pagination.Page > 0 && pagination.TotalPages > 0 {
		fmt.Fprintf(w, "Page %d of %d - %s of %s items",
			pagination.Page, pagination.TotalPages,
			humanInt(int64(shown)), humanInt(int64(pagination.TotalItems)))
	} else {
		fmt.Fprintf(w, "%s items", humanInt(int64(shown)))
	}
	if pagination.HasMore {
		fmt.Fprint(w, " - more available (use --all)")
	}
	fmt.Fprintln(w)
}

func humanInt(number int64) string {
	text := strconv.FormatInt(number, 10)
	negative := strings.HasPrefix(text, "-")
	if negative {
		text = text[1:]
	}
	var parts []string
	for len(text) > 3 {
		parts = append([]string{text[len(text)-3:]}, parts...)
		text = text[:len(text)-3]
	}
	parts = append([]string{text}, parts...)
	result := strings.Join(parts, ",")
	if negative {
		result = "-" + result
	}
	return result
}

func humanBytes(bytes int64) string {
	if bytes <= 0 {
		return "-"
	}
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	divisor, exponent := int64(unit), 0
	for value := bytes / unit; value >= unit; value /= unit {
		divisor *= unit
		exponent++
	}
	return fmt.Sprintf("%.2f %ciB", float64(bytes)/float64(divisor), "KMGTPE"[exponent])
}

func deref(value *string) string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return "-"
	}
	return *value
}

func orDash(value string) string {
	if strings.TrimSpace(value) == "" {
		return "-"
	}
	return value
}

func joinOrDash(values []string) string {
	if len(values) == 0 {
		return "-"
	}
	return strings.Join(values, ", ")
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

func onlineOffline(offline bool) string {
	if offline {
		return "offline"
	}
	return "online"
}

func formatTime(value string) string {
	if strings.TrimSpace(value) == "" {
		return "-"
	}
	if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return parsed.UTC().Format("2006-01-02 15:04:05")
	}
	return value
}

package cli

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"fortforge/internal/api"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func isUUID(value string) bool {
	return uuidPattern.MatchString(strings.TrimSpace(value))
}

func normalizeVersion(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.Join(strings.Fields(value), " ")
	return strings.TrimPrefix(value, "v")
}

// resolveBuild accepts a UUID or a version and returns the matching build.
// When a version exists on several platforms, it reports the candidates.
func (a *App) resolveBuild(ctx context.Context, client *api.Client, arg string, platforms []string) (*api.Build, error) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return nil, errors.New("a build ID or version is required")
	}
	if isUUID(arg) {
		return client.GetBuild(ctx, arg)
	}

	filter := api.BuildFilter{
		Search:    arg,
		Platforms: []string(platforms),
		PerPage:   100,
	}
	response, err := client.ListBuilds(ctx, filter)
	if err != nil {
		return nil, err
	}

	matches := exactBuilds(response.Data, arg)
	if len(matches) == 0 {
		// UEFN builds are hidden from the default public list.
		filter.Type = "uefn"
		uefnResponse, uefnErr := client.ListBuilds(ctx, filter)
		if uefnErr == nil {
			matches = exactBuilds(uefnResponse.Data, arg)
			response.Data = append(response.Data, uefnResponse.Data...)
		}
	}
	if len(matches) == 0 {
		matches = dedupeBuilds(response.Data)
	}

	switch len(matches) {
	case 0:
		return nil, fmt.Errorf("no build found for %q", arg)
	case 1:
		return &matches[0], nil
	default:
		if preferred, ok := preferredBuild(matches); ok {
			return &preferred, nil
		}
		return nil, ambiguousBuildError(arg, matches)
	}
}

// preferredBuild picks the only complete build when duplicate catalogue rows
// share a version and platform (for example a stub with no file).
func preferredBuild(builds []api.Build) (api.Build, bool) {
	platform := builds[0].Platform
	for _, build := range builds[1:] {
		if build.Platform != platform {
			return api.Build{}, false
		}
	}
	complete := []api.Build{}
	for _, build := range builds {
		if build.FileSizeBytes > 0 || build.UEFNSizeBytes > 0 {
			complete = append(complete, build)
		}
	}
	if len(complete) == 1 {
		return complete[0], true
	}
	return api.Build{}, false
}

func exactBuilds(builds []api.Build, arg string) []api.Build {
	target := normalizeVersion(arg)
	matches := []api.Build{}
	for _, build := range builds {
		if normalizeVersion(build.Version) == target {
			matches = append(matches, build)
		}
	}
	return matches
}

func dedupeBuilds(builds []api.Build) []api.Build {
	seen := map[string]bool{}
	result := []api.Build{}
	for _, build := range builds {
		if seen[build.ID] {
			continue
		}
		seen[build.ID] = true
		result = append(result, build)
	}
	return result
}

func ambiguousBuildError(arg string, builds []api.Build) error {
	var message strings.Builder
	fmt.Fprintf(&message, "multiple builds match %q; pass the build ID, or use --platform if they differ:", arg)
	limit := len(builds)
	if limit > 8 {
		limit = 8
	}
	for _, build := range builds[:limit] {
		fmt.Fprintf(&message, "\n  %s  %s  %s", build.ID, build.Version, build.Platform)
	}
	if len(builds) > limit {
		fmt.Fprintf(&message, "\n  ... and %d more", len(builds)-limit)
	}
	return errors.New(message.String())
}

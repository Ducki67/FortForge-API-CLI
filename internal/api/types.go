package api

import (
	"net/url"
	"strconv"
	"strings"
)

// Build is a public catalogue entry.
type Build struct {
	ID            string       `json:"id"`
	Title         string       `json:"title"`
	Slug          string       `json:"slug"`
	Version       string       `json:"version"`
	ThumbnailURL  string       `json:"thumbnail_url"`
	Tags          []string     `json:"tags"`
	Platform      string       `json:"platform"`
	Type          string       `json:"type"`
	DownloadCount int64        `json:"download_count"`
	CreatedAt     string       `json:"created_at"`
	UpdatedAt     string       `json:"updated_at"`
	ReleaseDate   *string      `json:"release_date"`
	FileSizeBytes int64        `json:"file_size_bytes"`
	UEFNSizeBytes int64        `json:"uefn_size_bytes"`
	Availability  Availability `json:"availability"`

	// Single build responses only.
	Author      string `json:"author,omitempty"`
	DownloadURL string `json:"download_url,omitempty"`
}

type Availability struct {
	HasAES      bool `json:"has_aes"`
	HasMappings bool `json:"has_mappings"`
	HasUEFN     bool `json:"has_uefn"`
	LinkOffline bool `json:"link_offline"`
}

// FullBuild is the partner build record.
type FullBuild struct {
	Build

	EngineVersion         *string `json:"engine_version"`
	CLNumber              *string `json:"cl_number"`
	DownloadSource        *string `json:"download_source"`
	MappingsSource        *string `json:"mappings_source"`
	UEFNSource            *string `json:"uefn_source"`
	Credits               *string `json:"credits"`
	HasLiveEvent          bool    `json:"has_live_event"`
	HasHDTextures         bool    `json:"has_hd_textures"`
	IsActive              bool    `json:"is_active"`
	BuildDownloadCount    int64   `json:"build_download_count"`
	MappingsDownloadCount int64   `json:"mappings_download_count"`
	UEFNDownloadCount     int64   `json:"uefn_download_count"`
	LastDownloadedAt      *string `json:"last_downloaded_at"`
	DisplayOrder          int     `json:"display_order"`
}

type Tag struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

type Stats struct {
	TotalBuilds            int            `json:"total_builds"`
	TotalChapters          int            `json:"total_chapters"`
	TotalSeasons           int            `json:"total_seasons"`
	TotalUEFNBuilds        int            `json:"total_uefn_builds"`
	TotalDownloads         int64          `json:"total_downloads"`
	TotalBuildDownloads    int64          `json:"total_build_downloads"`
	TotalMappingsDownloads int64          `json:"total_mappings_downloads"`
	TotalUEFNDownloads     int64          `json:"total_uefn_downloads"`
	Platforms              map[string]int `json:"platforms"`
}

type DownloadLink struct {
	URL           string  `json:"url"`
	ExpiresAt     *string `json:"expires_at"`
	FileSizeBytes int64   `json:"file_size_bytes"`
}

type PartnerDownload struct {
	URL           string  `json:"url"`
	ExpiresAt     *string `json:"expires_at"`
	FileSizeBytes int64   `json:"file_size_bytes"`
	Provider      string  `json:"provider"`
}

type DynamicKey struct {
	Pakchunk string `json:"pakchunk"`
	Key      string `json:"key"`
}

type AESRecord struct {
	ID             string       `json:"id"`
	Title          string       `json:"title"`
	Version        string       `json:"version"`
	Chapter        *string      `json:"chapter"`
	Season         *string      `json:"season"`
	AESKeyMain     *string      `json:"aes_key_main"`
	AESKeysDynamic []DynamicKey `json:"aes_keys_dynamic"`
	UpdatedAt      string       `json:"updated_at"`
}

type ArchiveFile struct {
	Key      string  `json:"key"`
	Name     string  `json:"name"`
	Folder   string  `json:"folder"`
	Ext      string  `json:"ext"`
	Size     int64   `json:"size"`
	Modified *string `json:"modified"`
	Build    *string `json:"build"`
	URL      string  `json:"url"`
}

type ArchiveResponse struct {
	Files       []ArchiveFile `json:"files"`
	Total       int           `json:"total"`
	Overall     int           `json:"overall"`
	NextCursor  *string       `json:"nextCursor"`
	Partial     bool          `json:"partial"`
	Stale       bool          `json:"stale"`
	GeneratedAt string        `json:"generatedAt"`
}

type ChangePayload struct {
	ID           string  `json:"id"`
	BuildVersion string  `json:"build_version"`
	Chapter      *string `json:"chapter"`
	Season       *string `json:"season"`
	ReleaseDate  *string `json:"release_date"`
	IsActive     *bool   `json:"is_active"`
	FileSize     *int64  `json:"file_size"`
	UEFNSize     *int64  `json:"uefn_size"`
	ImageURL     *string `json:"image_url"`
	HasAES       *bool   `json:"has_aes"`
	HasMappings  *bool   `json:"has_mappings"`
	HasUEFN      *bool   `json:"has_uefn"`
	UpdatedAt    *string `json:"updated_at"`
}

type ChangeEvent struct {
	SequenceID int64         `json:"sequence_id"`
	BuildID    string        `json:"build_id"`
	Operation  string        `json:"operation"`
	Payload    ChangePayload `json:"payload"`
	ChangedAt  string        `json:"changed_at"`
}

type Pagination struct {
	Page       int     `json:"page"`
	PerPage    int     `json:"per_page"`
	TotalItems int     `json:"total_items"`
	TotalPages int     `json:"total_pages"`
	NextCursor *string `json:"next_cursor"`
	HasMore    bool    `json:"has_more"`
}

type ListResponse[T any] struct {
	Data       []T        `json:"data"`
	Pagination Pagination `json:"pagination"`
}

type DataResponse[T any] struct {
	Data []T `json:"data"`
}

type ChangesPagination struct {
	Cursor     string `json:"cursor"`
	Limit      int    `json:"limit"`
	NextCursor string `json:"next_cursor"`
	HasMore    bool   `json:"has_more"`
	Watermark  string `json:"watermark"`
}

type ChangesResponse struct {
	Data       []ChangeEvent     `json:"data"`
	Pagination ChangesPagination `json:"pagination"`
}

// BuildFilter mirrors the shared filter and paging parameters of the build
// list endpoints. Zero values are omitted from requests.
type BuildFilter struct {
	Search          string
	Chapter         string
	Season          string
	Platforms       []string
	Type            string
	RequireAnyTags  []string
	RequireAllTags  []string
	HasAES          *bool
	HasMappings     *bool
	HasUEFN         *bool
	ReleaseFrom     string
	ReleaseTo       string
	UpdatedSince    string
	Sort            string
	Page            int
	PerPage         int
	Cursor          string
	Limit           int
	IncludeInactive *bool
}

func (f BuildFilter) query() url.Values {
	q := url.Values{}
	set := func(key, value string) {
		if value != "" {
			q.Set(key, value)
		}
	}
	set("search", f.Search)
	set("chapter", f.Chapter)
	set("season", f.Season)
	set("type", f.Type)
	set("sort", f.Sort)
	set("release_from", f.ReleaseFrom)
	set("release_to", f.ReleaseTo)
	set("updated_since", f.UpdatedSince)

	if len(f.Platforms) > 0 {
		q.Set("platform", strings.Join(f.Platforms, ","))
	}
	for _, tag := range f.RequireAnyTags {
		q.Add("requireAnyTags", tag)
	}
	for _, tag := range f.RequireAllTags {
		q.Add("requireAllTags", tag)
	}
	if f.HasAES != nil {
		q.Set("has_aes", strconv.FormatBool(*f.HasAES))
	}
	if f.HasMappings != nil {
		q.Set("has_mappings", strconv.FormatBool(*f.HasMappings))
	}
	if f.HasUEFN != nil {
		q.Set("has_uefn", strconv.FormatBool(*f.HasUEFN))
	}
	if f.Page != 0 {
		q.Set("page", strconv.Itoa(f.Page))
	}
	if f.PerPage != 0 {
		q.Set("per_page", strconv.Itoa(f.PerPage))
	}
	if f.Cursor != "" {
		q.Set("cursor", f.Cursor)
	}
	if f.Limit != 0 {
		q.Set("limit", strconv.Itoa(f.Limit))
	}
	if f.IncludeInactive != nil {
		q.Set("include_inactive", strconv.FormatBool(*f.IncludeInactive))
	}
	return q
}

// filterQuery drops paging and sorting for endpoints that only take filters.
func (f BuildFilter) filterQuery() url.Values {
	q := f.query()
	for _, key := range []string{"page", "per_page", "cursor", "limit", "sort"} {
		q.Del(key)
	}
	return q
}

func (f BuildFilter) searchBody() map[string]any {
	body := map[string]any{}
	if f.Search != "" {
		body["search"] = f.Search
	}
	if f.Chapter != "" {
		body["chapter"] = f.Chapter
	}
	if f.Season != "" {
		body["season"] = f.Season
	}
	if f.Type != "" {
		body["type"] = f.Type
	}
	if len(f.Platforms) > 0 {
		body["platforms"] = f.Platforms
	}
	if len(f.RequireAnyTags) > 0 {
		body["requireAnyTags"] = f.RequireAnyTags
	}
	if len(f.RequireAllTags) > 0 {
		body["requireAllTags"] = f.RequireAllTags
	}
	if f.HasAES != nil {
		body["has_aes"] = *f.HasAES
	}
	if f.HasMappings != nil {
		body["has_mappings"] = *f.HasMappings
	}
	if f.HasUEFN != nil {
		body["has_uefn"] = *f.HasUEFN
	}
	if f.ReleaseFrom != "" {
		body["release_from"] = f.ReleaseFrom
	}
	if f.ReleaseTo != "" {
		body["release_to"] = f.ReleaseTo
	}
	if f.UpdatedSince != "" {
		body["updated_since"] = f.UpdatedSince
	}
	if f.Sort != "" {
		body["sort"] = f.Sort
	}
	if f.Page != 0 {
		body["page"] = f.Page
	}
	if f.PerPage != 0 {
		body["per_page"] = f.PerPage
	}
	if f.Cursor != "" {
		body["cursor"] = f.Cursor
	}
	if f.Limit != 0 {
		body["limit"] = f.Limit
	}
	return body
}

type ArchiveQuery struct {
	Q       string
	Sort    string
	Dir     string
	Limit   int
	Cursor  string
	Refresh bool
}

func (q ArchiveQuery) values() url.Values {
	v := url.Values{}
	if q.Q != "" {
		v.Set("q", q.Q)
	}
	if q.Sort != "" {
		v.Set("sort", q.Sort)
	}
	if q.Dir != "" {
		v.Set("dir", q.Dir)
	}
	if q.Limit != 0 {
		v.Set("limit", strconv.Itoa(q.Limit))
	}
	if q.Cursor != "" {
		v.Set("cursor", q.Cursor)
	}
	if q.Refresh {
		v.Set("refresh", "1")
	}
	return v
}

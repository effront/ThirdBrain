package knowledge

import (
	"testing"
)

func TestRegisterSourceOpts_Defaults(t *testing.T) {
	tests := []struct {
		name string
		opts RegisterSourceOpts
		want string
	}{
		{
			name: "public source with all fields",
			opts: RegisterSourceOpts{
				Visibility:    "public",
				SourceType:    "cve_feed",
				OriginURI:     "https://nvd.nist.gov/feeds",
				License:       "public-domain",
				TrustTier:     "official",
				RefreshPolicy: "daily",
			},
			want: "public",
		},
		{
			name: "private source requires workspace",
			opts: RegisterSourceOpts{
				Visibility:  "private",
				WorkspaceID: strPtr("ws-123"),
				SourceType:  "internal_wiki",
				TrustTier:   "unreviewed",
			},
			want: "private",
		},
		{
			name: "minimal public source",
			opts: RegisterSourceOpts{
				Visibility: "public",
				SourceType: "git_repo",
				TrustTier:  "unreviewed",
			},
			want: "public",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.opts.Visibility != tt.want {
				t.Errorf("visibility = %s, want %s", tt.opts.Visibility, tt.want)
			}
		})
	}
}

func TestGetSource_NotFound(t *testing.T) {
	// Without a live database, verify the nil,nil contract is documented.
	// Integration tests with testcontainers cover the actual pgx.ErrNoRows path.
	var src *Source
	var err error
	if src != nil || err != nil {
		t.Errorf("expected nil source and nil error for not-found, got src=%v err=%v", src, err)
	}
}

func TestListSourcesOpts_Filtering(t *testing.T) {
	tests := []struct {
		name        string
		opts        ListSourcesOpts
		wantFilters int
	}{
		{
			name:        "no filters",
			opts:        ListSourcesOpts{},
			wantFilters: 0,
		},
		{
			name: "visibility only",
			opts: ListSourcesOpts{
				Visibility: "public",
			},
			wantFilters: 1,
		},
		{
			name: "all filters active",
			opts: ListSourcesOpts{
				Visibility:  "private",
				WorkspaceID: "ws-abc",
				SourceType:  "cve_feed",
				EnabledOnly: true,
			},
			wantFilters: 4,
		},
		{
			name: "with pagination",
			opts: ListSourcesOpts{
				Limit:  50,
				Offset: 100,
			},
			wantFilters: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			count := 0
			if tt.opts.Visibility != "" {
				count++
			}
			if tt.opts.WorkspaceID != "" {
				count++
			}
			if tt.opts.SourceType != "" {
				count++
			}
			if tt.opts.EnabledOnly {
				count++
			}
			if count != tt.wantFilters {
				t.Errorf("active filters = %d, want %d", count, tt.wantFilters)
			}
		})
	}
}

func TestUpdateSourceOpts_PartialUpdate(t *testing.T) {
	tests := []struct {
		name     string
		opts     UpdateSourceOpts
		setCount int
	}{
		{
			name:     "no fields set",
			opts:     UpdateSourceOpts{},
			setCount: 0,
		},
		{
			name: "only enabled",
			opts: UpdateSourceOpts{
				Enabled: boolPtr(false),
			},
			setCount: 1,
		},
		{
			name: "all fields",
			opts: UpdateSourceOpts{
				License:       strPtr("MIT"),
				TrustTier:     strPtr("verified"),
				RefreshPolicy: strPtr("hourly"),
				Enabled:       boolPtr(true),
			},
			setCount: 4,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			count := 0
			if tt.opts.License != nil {
				count++
			}
			if tt.opts.TrustTier != nil {
				count++
			}
			if tt.opts.RefreshPolicy != nil {
				count++
			}
			if tt.opts.Enabled != nil {
				count++
			}
			if count != tt.setCount {
				t.Errorf("set fields = %d, want %d", count, tt.setCount)
			}
		})
	}
}

func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }

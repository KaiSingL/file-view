package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsNewer(t *testing.T) {
	cases := []struct {
		current, latest string
		want            bool
	}{
		{"1.1.0", "1.2.0", true},
		{"1.1.0", "v1.2.0", true},
		{"v1.1.0", "1.1.0", false},
		{"1.2.0", "1.1.9", false},
		{"1.9.9", "1.10.0", true},
		{"1.2.0-beta.2", "1.2.0", true},
		{"1.2.1", "1.2.1-beta.1", false},
		{"1.2.0-beta.1", "1.2.0-beta.2", true},
		{"1.2.0+a", "1.2.0+b", false},
	}
	for _, tc := range cases {
		got, err := IsNewer(tc.current, tc.latest)
		if err != nil {
			t.Errorf("IsNewer(%q, %q): %v", tc.current, tc.latest, err)
			continue
		}
		if got != tc.want {
			t.Errorf("IsNewer(%q, %q) = %v, want %v", tc.current, tc.latest, got, tc.want)
		}
	}
	for _, pair := range [][2]string{{"", "1.0.0"}, {"1.0.0", "latest"}, {"1.0", "not-a-version"}} {
		if _, err := IsNewer(pair[0], pair[1]); err == nil {
			t.Errorf("IsNewer(%q, %q) succeeded, want error", pair[0], pair[1])
		}
	}
}

func TestLatest(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		current string
		wantTag string
		wantURL string
		wantErr bool
	}{
		{
			name:    "newer release",
			status:  200,
			body:    `{"tag_name":"v1.2.0","html_url":"https://github.com/KaiSingL/file_explorer/releases/tag/v1.2.0"}`,
			current: "1.1.0",
			wantTag: "v1.2.0",
			wantURL: "https://github.com/KaiSingL/file_explorer/releases/tag/v1.2.0",
		},
		{
			name:    "same release",
			status:  200,
			body:    `{"tag_name":"1.1.0","html_url":"https://github.com/x/y/releases/tag/1.1.0"}`,
			current: "1.1.0",
		},
		{
			name:    "older release",
			status:  200,
			body:    `{"tag_name":"v1.0.9","html_url":"https://github.com/x/y/releases/tag/v1.0.9"}`,
			current: "1.1.0",
		},
		{
			name:    "prerelease ignored",
			status:  200,
			body:    `{"tag_name":"v2.0.0","prerelease":true}`,
			current: "1.1.0",
		},
		{
			name:    "draft ignored",
			status:  200,
			body:    `{"tag_name":"v2.0.0","draft":true}`,
			current: "1.1.0",
		},
		{
			name:    "fallback release url",
			status:  200,
			body:    `{"tag_name":"v1.2.0","html_url":"http://insecure.example"}`,
			current: "1.1.0",
			wantTag: "v1.2.0",
			wantURL: "https://github.com/KaiSingL/file_explorer/releases/tag/v1.2.0",
		},
		{
			name:    "not found",
			status:  404,
			body:    `{"message":"Not Found"}`,
			current: "1.1.0",
			wantErr: true,
		},
		{
			name:    "bad json",
			status:  200,
			body:    `{`,
			current: "1.1.0",
			wantErr: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath, gotAccept, gotAgent string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				gotAccept = r.Header.Get("Accept")
				gotAgent = r.Header.Get("User-Agent")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			c := &Client{HTTP: srv.Client(), APIBase: srv.URL}
			rel, err := c.Latest(context.Background(), RepoOwner, RepoName, tc.current)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected an error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if gotPath != "/repos/KaiSingL/file_explorer/releases/latest" {
				t.Errorf("path = %q", gotPath)
			}
			if gotAccept != "application/vnd.github+json" {
				t.Errorf("Accept = %q", gotAccept)
			}
			if gotAgent != "File View/"+tc.current {
				t.Errorf("User-Agent = %q", gotAgent)
			}
			if tc.wantTag == "" {
				if rel != nil {
					t.Fatalf("got release %+v, want nil", rel)
				}
				return
			}
			if rel == nil || rel.Tag != tc.wantTag || rel.URL != tc.wantURL || rel.Version == "" {
				t.Fatalf("got release %+v, want tag %q url %q", rel, tc.wantTag, tc.wantURL)
			}
		})
	}
}

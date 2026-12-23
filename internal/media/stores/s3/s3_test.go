package s3

import (
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/abhinavxd/libredesk/internal/media/models"
	"github.com/google/uuid"
)

func TestPutStoresSafeContentHeaders(t *testing.T) {
	tests := []struct {
		contentType string
		wantType    string
		disposition string
	}{
		{"image/svg+xml", "image/svg+xml", "attachment"},
		{"IMAGE/SVG+XML; x", "image/svg+xml", "attachment"},
		{`image/svg+xml; charset="unterminated`, "image/svg+xml", "attachment"},
		{"image/svg+xml; charset=utf-8; charset=ascii", "application/octet-stream", "attachment"},
		{"text/plain,image/svg+xml", "application/octet-stream", "attachment"},
		{"image/x+xml", "image/x+xml", "attachment"},
		{"text/html", "text/html", "attachment"},
		{"", "application/octet-stream", "attachment"},
		{"image/png", "image/png", "inline"},
		{"video/mp4", "video/mp4", "inline"},
		{"application/pdf", "application/pdf", "inline"},
	}
	for _, tt := range tests {
		t.Run(tt.contentType, func(t *testing.T) {
			body := `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`
			requests := make(chan http.Header, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPut || r.URL.Path != "/test-bucket/uploads/file" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				got, err := io.ReadAll(r.Body)
				if err != nil || string(got) != body {
					t.Errorf("uploaded body = %q, error = %v", got, err)
				}
				requests <- r.Header.Clone()
				w.WriteHeader(http.StatusOK)
			}))
			defer server.Close()

			store, err := New(Opt{
				URL:        server.URL,
				PublicURL:  "https://cdn.example.com",
				AccessKey:  uuid.NewString(),
				SecretKey:  uuid.NewString(),
				Region:     "test-region",
				Bucket:     "test-bucket",
				BucketPath: "uploads",
				BucketType: "private",
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := store.Put("file", tt.contentType, strings.NewReader(body)); err != nil {
				t.Fatal(err)
			}

			headers := <-requests
			if got := headers.Get("Content-Type"); got != tt.wantType {
				t.Errorf("Content-Type = %q, want %q", got, tt.wantType)
			}
			if got := headers.Get("Content-Disposition"); got != tt.disposition {
				t.Errorf("Content-Disposition = %q, want %q", got, tt.disposition)
			}
		})
	}
}

func TestGetURLPreservesPublicURLs(t *testing.T) {
	tests := []struct {
		name        string
		bucketType  string
		publicURL   string
		disposition string
		wantHost    string
		wantPath    string
		wantSigned  bool
	}{
		{"private download", "private", "", models.DispositionAttachment, "storage.example.com", "/test-bucket/uploads/existing-file", true},
		{"private inline", "private", "", models.DispositionInline, "storage.example.com", "/test-bucket/uploads/existing-file", true},
		{"private custom download", "private", "https://cdn.example.com", models.DispositionAttachment, "cdn.example.com", "/uploads/existing-file", false},
		{"private custom inline", "private", "https://cdn.example.com", models.DispositionInline, "cdn.example.com", "/uploads/existing-file", false},
		{"private custom trailing slash", "private", "https://cdn.example.com/", models.DispositionInline, "cdn.example.com", "/uploads/existing-file", false},
		{"private custom path prefix trailing slash", "private", "https://cdn.example.com/assets/", models.DispositionInline, "cdn.example.com", "/assets/uploads/existing-file", false},
		{"public download", "public", "", models.DispositionAttachment, "storage.example.com", "/test-bucket/uploads/existing-file", false},
		{"public inline", "public", "", models.DispositionInline, "storage.example.com", "/test-bucket/uploads/existing-file", false},
		{"public custom download", "public", "https://cdn.example.com", models.DispositionAttachment, "cdn.example.com", "/uploads/existing-file", false},
		{"public custom inline", "public", "https://cdn.example.com", models.DispositionInline, "cdn.example.com", "/uploads/existing-file", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, err := New(Opt{
				URL:        "https://storage.example.com",
				PublicURL:  tt.publicURL,
				AccessKey:  uuid.NewString(),
				SecretKey:  uuid.NewString(),
				Region:     "test-region",
				Bucket:     "test-bucket",
				BucketPath: "uploads",
				BucketType: tt.bucketType,
			})
			if err != nil {
				t.Fatal(err)
			}
			filename := "customer attachment.svg"
			u, err := url.Parse(store.GetURL("existing-file", tt.disposition, filename))
			if err != nil {
				t.Fatal(err)
			}

			if u.Host != tt.wantHost || u.Path != tt.wantPath {
				t.Errorf("URL target = %s%s, want %s%s", u.Host, u.Path, tt.wantHost, tt.wantPath)
			}
			query := u.Query()
			if got := query.Get("X-Amz-Signature") != ""; got != tt.wantSigned {
				t.Errorf("signed URL = %v, want %v", got, tt.wantSigned)
			}
			if tt.wantSigned {
				got, params, err := mime.ParseMediaType(query.Get("response-content-disposition"))
				if err != nil || got != tt.disposition || params["filename"] != filename {
					t.Errorf("download disposition = %q, filename = %q, error = %v", got, params["filename"], err)
				}
			} else if u.RawQuery != "" {
				t.Error("public URL has unexpected query parameters")
			}
		})
	}
}

func TestClientMediaUUIDFromURL(t *testing.T) {
	const mediaUUID = "d0355103-455f-4c7d-b9c7-86e9254fe119"
	newClient := func(t *testing.T, opts Opt) *Client {
		t.Helper()
		opts.AccessKey = uuid.NewString()
		opts.SecretKey = uuid.NewString()
		opts.Region = "test-region"
		store, err := New(opts)
		if err != nil {
			t.Fatal(err)
		}
		return store.(*Client)
	}

	generated := []struct {
		name       string
		opts       Opt
		objectName string
		want       string
	}{
		{
			name:       "path_style_presigned",
			opts:       Opt{URL: "https://storage.example.com", Bucket: "test-bucket", BucketPath: "uploads", BucketType: "private"},
			objectName: mediaUUID,
			want:       mediaUUID,
		},
		{
			name:       "public_bucket_default_path",
			opts:       Opt{URL: "https://storage.example.com", Bucket: "test-bucket", BucketPath: "uploads", BucketType: "public"},
			objectName: mediaUUID,
			want:       mediaUUID,
		},
		{
			name:       "custom_public_url_with_path_prefix_and_trailing_slash",
			opts:       Opt{URL: "https://storage.example.com", PublicURL: "https://cdn.example.com/assets/", Bucket: "test-bucket", BucketPath: "tenant/uploads"},
			objectName: mediaUUID,
			want:       mediaUUID,
		},
		{
			name:       "custom_public_url_trailing_slash",
			opts:       Opt{URL: "https://storage.example.com", PublicURL: "https://cdn.example.com/", Bucket: "test-bucket", BucketPath: "uploads"},
			objectName: mediaUUID,
			want:       mediaUUID,
		},
		{
			name:       "custom_public_url_without_bucket_path",
			opts:       Opt{URL: "https://storage.example.com", PublicURL: "https://cdn.example.com", Bucket: "test-bucket"},
			objectName: mediaUUID,
			want:       mediaUUID,
		},
		{
			name:       "endpoint_with_path_prefix",
			opts:       Opt{URL: "https://storage.example.com/s3", Bucket: "test-bucket", BucketPath: "uploads", BucketType: "public"},
			objectName: mediaUUID,
			want:       mediaUUID,
		},
		{
			name:       "uppercase_uuid",
			opts:       Opt{URL: "https://storage.example.com", Bucket: "test-bucket", BucketPath: "uploads", BucketType: "public"},
			objectName: strings.ToUpper(mediaUUID),
			want:       mediaUUID,
		},
	}
	for _, tt := range generated {
		t.Run(tt.name, func(t *testing.T) {
			client := newClient(t, tt.opts)
			rawURL := client.GetURL(tt.objectName, models.DispositionInline, "shot.png")
			u, err := url.Parse(rawURL)
			if err != nil {
				t.Fatal(err)
			}
			if got := client.MediaUUIDFromURL(u); got != tt.want {
				t.Errorf("MediaUUIDFromURL(%q) = %q, want %q", rawURL, got, tt.want)
			}
		})
	}

	t.Run("presigned_query_with_html_entities", func(t *testing.T) {
		client := newClient(t, Opt{URL: "https://storage.example.com", Bucket: "test-bucket", BucketPath: "uploads", BucketType: "private"})
		rawURL := strings.ReplaceAll(client.GetURL(mediaUUID, models.DispositionInline, "shot.png"), "&", "&amp;")
		u, err := url.Parse(rawURL)
		if err != nil {
			t.Fatal(err)
		}
		if got := client.MediaUUIDFromURL(u); got != mediaUUID {
			t.Errorf("MediaUUIDFromURL(%q) = %q, want %q", rawURL, got, mediaUUID)
		}
	})

	t.Run("virtual_hosted", func(t *testing.T) {
		client := &Client{opts: Opt{URL: "https://s3.ap-south-1.amazonaws.com", Bucket: "my-bucket", BucketPath: "uploads"}}
		rawURL := "https://my-bucket.s3.ap-south-1.amazonaws.com/uploads/" + mediaUUID
		u, err := url.Parse(rawURL)
		if err != nil {
			t.Fatal(err)
		}
		if got := client.MediaUUIDFromURL(u); got != mediaUUID {
			t.Errorf("MediaUUIDFromURL(%q) = %q, want %q", rawURL, got, mediaUUID)
		}
	})

	negative := []struct {
		name   string
		opts   Opt
		rawURL string
	}{
		{
			name:   "extension_suffix_ignored",
			opts:   Opt{URL: "https://storage.example.com", Bucket: "test-bucket", BucketPath: "uploads"},
			rawURL: "https://storage.example.com/test-bucket/uploads/" + mediaUUID + ".png",
		},
		{
			name:   "uuid_only_in_query_ignored",
			opts:   Opt{URL: "https://storage.example.com", Bucket: "test-bucket", BucketPath: "uploads"},
			rawURL: "https://storage.example.com/test-bucket/uploads?id=" + mediaUUID,
		},
		{
			name:   "extra_path_segment_ignored",
			opts:   Opt{URL: "https://storage.example.com", Bucket: "test-bucket", BucketPath: "uploads"},
			rawURL: "https://storage.example.com/test-bucket/uploads/" + mediaUUID + "/extra",
		},
		{
			name:   "wrong_host_ignored",
			opts:   Opt{URL: "https://storage.example.com", Bucket: "test-bucket", BucketPath: "uploads"},
			rawURL: "https://evil.example.com/test-bucket/uploads/" + mediaUUID,
		},
		{
			name:   "wrong_bucket_ignored",
			opts:   Opt{URL: "https://storage.example.com", Bucket: "test-bucket", BucketPath: "uploads"},
			rawURL: "https://storage.example.com/other-bucket/uploads/" + mediaUUID,
		},
	}
	for _, tt := range negative {
		t.Run(tt.name, func(t *testing.T) {
			u, err := url.Parse(tt.rawURL)
			if err != nil {
				t.Fatal(err)
			}
			client := &Client{opts: tt.opts}
			if got := client.MediaUUIDFromURL(u); got != "" {
				t.Errorf("MediaUUIDFromURL(%q) = %q, want empty", tt.rawURL, got)
			}
		})
	}
}

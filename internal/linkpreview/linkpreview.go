// Package linkpreview fetches safe link metadata and proxies remote images.
package linkpreview

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gabriel-vasile/mimetype"
	"github.com/redis/go-redis/v9"
	"github.com/zerodha/logf"
)

const (
	previewTimeout       = 5 * time.Second
	imageProxyTimeout    = 10 * time.Second
	oEmbedTimeout        = 2 * time.Second
	previewBodyLimit     = 512 << 10
	oEmbedBodyLimit      = 64 << 10
	imageBodyLimit       = 5 << 20
	imageSniffSize       = 512
	previewCacheTTL      = 24 * time.Hour
	previewFailureTTL    = 5 * time.Minute
	maxPreviewsPerCall   = 8
	maxPreviewConcurrent = 4
	maxRedirects         = 3
	userAgent            = "LibreDesk-LinkPreview/1.0"
)

// Preview is the metadata shown in a link preview card.
type Preview struct {
	URL         string `json:"url"`
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Description string `json:"description"`
	SiteName    string `json:"site_name"`
	ImageURL    string `json:"image_url"`
	FaviconURL  string `json:"favicon_url"`
	Provider    string `json:"provider"`
}

// Manager fetches, caches and proxies previews.
type Manager struct {
	client       *http.Client
	redis        *redis.Client
	lo           *logf.Logger
	allowPrivate bool
}

// New creates a link preview manager. Private-address validation stays enabled
// unless allowPrivate is explicitly configured.
func New(client *http.Client, rdb *redis.Client, lo *logf.Logger, allowPrivate bool) *Manager {
	if client == nil {
		panic("linkpreview: HTTP client is required")
	}
	prepared := *client
	prepared.Jar = nil
	transport := prepared.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	if transport, ok := transport.(*http.Transport); ok {
		cloned := transport.Clone()
		cloned.DisableCompression = true
		prepared.Transport = cloned
	}

	manager := &Manager{
		client:       &prepared,
		redis:        rdb,
		lo:           lo,
		allowPrivate: allowPrivate,
	}
	prepared.CheckRedirect = func(request *http.Request, via []*http.Request) error {
		if len(via) > maxRedirects {
			return errors.New("too many redirects")
		}
		_, err := manager.normalizeURL(request.URL.String())
		return err
	}
	return manager
}

var errPreviewUnavailable = errors.New("link preview unavailable")

// GetMany returns successful previews for up to eight unique URLs.
func (m *Manager) GetMany(ctx context.Context, urls []string) []Preview {
	unique := make([]string, 0, min(len(urls), maxPreviewsPerCall))
	seen := make(map[string]bool, len(urls))
	for _, rawURL := range urls {
		if len(unique) == maxPreviewsPerCall {
			break
		}
		normalized, err := m.normalizeURL(rawURL)
		if err != nil {
			continue
		}
		key := normalized.String()
		if seen[key] {
			continue
		}
		seen[key] = true
		unique = append(unique, rawURL)
	}

	previews := make([]Preview, len(unique))
	ok := make([]bool, len(unique))
	sem := make(chan struct{}, maxPreviewConcurrent)
	done := make(chan struct{}, len(unique))
	for i, rawURL := range unique {
		go func() {
			sem <- struct{}{}
			defer func() {
				<-sem
				done <- struct{}{}
			}()
			preview, err := m.Get(ctx, rawURL)
			if err != nil {
				return
			}
			preview.URL = rawURL
			previews[i] = preview
			ok[i] = true
		}()
	}
	for range unique {
		<-done
	}

	out := make([]Preview, 0, len(unique))
	for i := range previews {
		if ok[i] {
			out = append(out, previews[i])
		}
	}
	return out
}

// Get returns metadata for one URL, using Redis as an optional cache.
func (m *Manager) Get(ctx context.Context, rawURL string) (Preview, error) {
	target, err := m.normalizeURL(rawURL)
	if err != nil {
		return Preview{}, err
	}
	cacheKey := previewCacheKey(target.String())
	if preview, cached, err := m.readCache(ctx, cacheKey); cached {
		if err != nil {
			return Preview{}, err
		}
		return preview, nil
	}

	preview, err := m.fetchPreview(ctx, target)
	if err != nil {
		m.writeCache(ctx, cacheKey, nil)
		return Preview{}, err
	}
	if previewIsEmpty(preview) {
		m.writeCache(ctx, cacheKey, nil)
		return Preview{}, errPreviewUnavailable
	}
	m.writeCache(ctx, cacheKey, &preview)
	return preview, nil
}

func (m *Manager) fetchPreview(ctx context.Context, target *url.URL) (Preview, error) {
	requestCtx, cancel := context.WithTimeout(ctx, previewTimeout)
	defer cancel()

	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, target.String(), nil)
	if err != nil {
		return Preview{}, err
	}
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Accept", "text/html, application/xhtml+xml;q=0.9")

	response, err := m.client.Do(request)
	if err != nil {
		return Preview{}, err
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return Preview{}, fmt.Errorf("upstream status %d", response.StatusCode)
	}

	declaredType := responseMediaType(response.Header.Get("Content-Type"))
	if isProxyImageType(declaredType) {
		return Preview{URL: target.String(), Kind: "image"}, nil
	}
	// Object storage serves extensionless comment attachments as a generic type,
	// so the declaration alone cannot rule an image out. Types outside the image
	// allow-list, SVG included, must not produce an image preview the proxy
	// would reject later.
	if isGenericContentType(declaredType) {
		head, err := io.ReadAll(io.LimitReader(response.Body, imageSniffSize))
		if err != nil {
			return Preview{}, err
		}
		if isProxyImageType(sniffImageType(head)) {
			return Preview{URL: target.String(), Kind: "image"}, nil
		}
		return Preview{}, fmt.Errorf("unsupported content type %q", declaredType)
	}
	if declaredType != "text/html" && declaredType != "application/xhtml+xml" {
		return Preview{}, fmt.Errorf("unsupported content type %q", declaredType)
	}

	preview, oEmbedURL := extractPreviewDocument(io.LimitReader(response.Body, previewBodyLimit), response.Request.URL)
	preview.URL = target.String()
	preview.Kind = "link"
	if oEmbedURL != "" {
		m.enrichWithOEmbed(requestCtx, oEmbedURL, &preview)
	}
	return preview, nil
}

func (m *Manager) enrichWithOEmbed(ctx context.Context, rawURL string, preview *Preview) {
	target, err := m.normalizeURL(rawURL)
	if err != nil {
		return
	}
	requestCtx, cancel := context.WithTimeout(ctx, oEmbedTimeout)
	defer cancel()

	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, target.String(), nil)
	if err != nil {
		return
	}
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Accept", "application/json")

	response, err := m.client.Do(request)
	if err != nil {
		return
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return
	}

	payload, err := io.ReadAll(io.LimitReader(response.Body, oEmbedBodyLimit))
	if err != nil {
		return
	}
	var data struct {
		Title        string `json:"title"`
		ThumbnailURL string `json:"thumbnail_url"`
		ProviderName string `json:"provider_name"`
		AuthorName   string `json:"author_name"`
	}
	if err := json.Unmarshal(payload, &data); err != nil {
		return
	}

	used := false
	if preview.Title == "" {
		preview.Title = truncate(data.Title, 200)
		used = used || preview.Title != ""
	}
	if preview.ImageURL == "" {
		preview.ImageURL = resolveHTTPURL(response.Request.URL, data.ThumbnailURL)
		used = used || preview.ImageURL != ""
	}
	if preview.SiteName == "" {
		preview.SiteName = truncate(data.ProviderName, 200)
		if preview.SiteName == "" {
			preview.SiteName = truncate(data.AuthorName, 200)
		}
		used = used || preview.SiteName != ""
	}
	if used {
		preview.Provider = "oembed"
	}
}

func previewIsEmpty(preview Preview) bool {
	return preview.Kind != "image" &&
		preview.Title == "" &&
		preview.Description == "" &&
		preview.SiteName == "" &&
		preview.ImageURL == ""
}

// ProxyImage streams an allow-listed raster image through the service.
func (m *Manager) ProxyImage(ctx context.Context, rawURL string, w http.ResponseWriter) (int, error) {
	target, err := m.normalizeURL(rawURL)
	if err != nil {
		return http.StatusBadRequest, err
	}

	requestCtx, cancel := context.WithTimeout(ctx, imageProxyTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, target.String(), nil)
	if err != nil {
		return http.StatusBadRequest, err
	}
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Accept", "image/*")

	response, err := m.client.Do(request)
	if err != nil {
		return http.StatusNotFound, err
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return http.StatusNotFound, fmt.Errorf("upstream status %d", response.StatusCode)
	}

	head, err := io.ReadAll(io.LimitReader(response.Body, imageSniffSize))
	if err != nil {
		return http.StatusNotFound, err
	}
	declaredType := responseMediaType(response.Header.Get("Content-Type"))
	if !isProxyImageType(declaredType) && !isGenericContentType(declaredType) {
		return http.StatusUnsupportedMediaType, fmt.Errorf("unsupported content type %q", declaredType)
	}
	// Every allow-listed magic number fits in the head, so the type is settled
	// before the body is buffered; a generic declaration with a non-image head
	// would otherwise cost up to imageBodyLimit bytes of bandwidth for a 415.
	sniffedType := sniffImageType(head)
	if !isProxyImageType(sniffedType) {
		return http.StatusUnsupportedMediaType, fmt.Errorf("content does not match an allowed image type: %q", sniffedType)
	}
	tail, err := io.ReadAll(io.LimitReader(response.Body, int64(imageBodyLimit-len(head))+1))
	if err != nil {
		return http.StatusNotFound, err
	}
	data := append(head, tail...)
	if len(data) > imageBodyLimit {
		return http.StatusNotFound, errors.New("image exceeds size limit")
	}

	header := w.Header()
	header.Set("Content-Type", sniffedType)
	header.Set("Content-Length", strconv.Itoa(len(data)))
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Disposition", "inline")
	header.Set("Cache-Control", "private, max-age=86400")
	header.Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(http.StatusOK)
	_, err = w.Write(data)
	return http.StatusOK, err
}

func (m *Manager) normalizeURL(rawURL string) (*url.URL, error) {
	target, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, err
	}
	target.Scheme = strings.ToLower(target.Scheme)
	if target.Scheme != "http" && target.Scheme != "https" {
		return nil, errors.New("only http and https URLs are allowed")
	}
	if target.User != nil {
		return nil, errors.New("URLs with user info are not allowed")
	}
	hostname := strings.ToLower(target.Hostname())
	if hostname == "" {
		return nil, errors.New("URL host is required")
	}
	if !m.allowPrivate {
		if err := validatePublicHost(hostname); err != nil {
			return nil, err
		}
	}

	port := target.Port()
	if (target.Scheme == "http" && port == "80") || (target.Scheme == "https" && port == "443") {
		port = ""
	}
	if port != "" {
		target.Host = net.JoinHostPort(hostname, port)
	} else if strings.Contains(hostname, ":") {
		target.Host = "[" + hostname + "]"
	} else {
		target.Host = hostname
	}
	target.Fragment = ""
	target.RawFragment = ""
	return target, nil
}

func validatePublicHost(hostname string) error {
	hostname = strings.TrimSuffix(hostname, ".")
	if hostname == "localhost" || strings.HasSuffix(hostname, ".localhost") {
		return errors.New("localhost URLs are not allowed")
	}
	address, err := netip.ParseAddr(hostname)
	if err != nil {
		return nil
	}
	address = address.Unmap()
	if !address.IsGlobalUnicast() || address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast() {
		return errors.New("private or reserved IP addresses are not allowed")
	}
	return nil
}

func responseMediaType(value string) string {
	mediaType, _, err := mime.ParseMediaType(value)
	if err != nil {
		return ""
	}
	return strings.ToLower(mediaType)
}

func isProxyImageType(contentType string) bool {
	switch contentType {
	case "image/jpeg", "image/png", "image/gif", "image/webp", "image/avif", "image/bmp":
		return true
	default:
		return false
	}
}

// isGenericContentType reports declarations that carry no information about the
// body, the same set internal/media treats as worth sniffing.
func isGenericContentType(contentType string) bool {
	switch contentType {
	case "", "application/octet-stream", "binary/octet-stream", "application/data", "application/binary":
		return true
	default:
		return false
	}
}

// sniffImageType reports what the bytes actually are: the stdlib signatures
// first, then deeper magic numbers for allow-listed types the stdlib misses,
// such as AVIF. Callers still apply the isProxyImageType allow list.
func sniffImageType(data []byte) string {
	detected := responseMediaType(http.DetectContentType(data))
	if detected != "" && detected != "application/octet-stream" {
		return detected
	}
	return responseMediaType(mimetype.Detect(data).String())
}

func previewCacheKey(normalizedURL string) string {
	sum := sha256.Sum256([]byte(normalizedURL))
	return "link_preview:v1:" + hex.EncodeToString(sum[:])
}

func (m *Manager) readCache(ctx context.Context, key string) (Preview, bool, error) {
	if m.redis == nil {
		return Preview{}, false, nil
	}
	value, err := m.redis.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return Preview{}, false, nil
	}
	if err != nil {
		m.lo.Warn("link preview cache read failed", "error", err)
		return Preview{}, false, nil
	}
	if string(value) == "null" {
		return Preview{}, true, errPreviewUnavailable
	}
	var preview Preview
	if err := json.Unmarshal(value, &preview); err != nil {
		m.lo.Warn("link preview cache decode failed", "error", err)
		return Preview{}, false, nil
	}
	return preview, true, nil
}

func (m *Manager) writeCache(ctx context.Context, key string, preview *Preview) {
	if m.redis == nil {
		return
	}
	value := []byte("null")
	ttl := previewFailureTTL
	if preview != nil {
		encoded, err := json.Marshal(preview)
		if err != nil {
			return
		}
		value = encoded
		ttl = previewCacheTTL
	}
	if err := m.redis.Set(ctx, key, value, ttl).Err(); err != nil {
		m.lo.Warn("link preview cache write failed", "error", err)
	}
}

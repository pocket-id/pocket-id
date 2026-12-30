//go:build !exclude_frontend

package frontend

import (
	"compress/gzip"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pocket-id/pocket-id/backend/internal/middleware"
)

//go:embed all:dist/*
var frontendFS embed.FS

// SvelteKit generates both gzip and Brotli sidecars for these extensions when precompress is enabled
var precompressedExtensions = map[string]struct{}{
	".css":  {},
	".html": {},
	".js":   {},
	".json": {},
	".md":   {},
	".mdx":  {},
	".mjs":  {},
	".svg":  {},
	".txt":  {},
	".wasm": {},
	".xml":  {},
}

var (
	indexHTML string
	// linkPreviewTexts holds the messages of link previews by locale and key
	linkPreviewTexts map[string]map[string]string
)

func init() {
	index, err := fs.ReadFile(frontendFS, "dist/index.html")
	if err != nil {
		panic(fmt.Errorf("failed to read index.html: %w", err))
	}
	indexHTML = string(index)

	texts, err := fs.ReadFile(frontendFS, "dist/link-previews.json")
	if err != nil {
		panic(fmt.Errorf("failed to read link-previews.json: %w", err))
	}
	err = json.Unmarshal(texts, &linkPreviewTexts)
	if err != nil {
		panic(fmt.Errorf("failed to parse link-previews.json: %w", err))
	}
}

// writeIndex writes the index.html page with the nonce on all its scripts and the link preview tags in its head
func writeIndex(w io.Writer, nonce string, previewTags string) error {
	// The replacer doesn't scan what it inserts, so nothing in the tags can receive the nonce
	_, err := strings.NewReplacer(
		"<script>", `<script nonce="`+nonce+`">`,
		"</head>", previewTags+"</head>",
	).WriteString(w, indexHTML)
	return err
}

// RegisterFrontend serves the SPA and sends visitors of a fresh install from the landing pages straight to the initial admin setup
func RegisterFrontend(router *gin.Engine, isSetupCompleted func(ctx context.Context) (bool, error), getAppName func(ctx context.Context) (string, error)) error {
	distFS, err := fs.Sub(frontendFS, "dist")
	if err != nil {
		return fmt.Errorf("failed to create sub FS: %w", err)
	}

	// Init the file server
	fileServer := NewFileServerWithCaching(http.FS(distFS))

	// Handler for Gin
	handler := func(c *gin.Context) {
		path := strings.TrimPrefix(c.Request.URL.Path, "/")

		if strings.HasSuffix(path, "/") {
			// The target is built from the path, because the serialized request URL turns "//example.com/" into a redirect to another host
			target := url.URL{Path: "/" + strings.Trim(path, "/"), RawQuery: c.Request.URL.RawQuery}
			c.Redirect(http.StatusMovedPermanently, target.String())
			return
		}

		if strings.HasPrefix(path, "api/") || strings.HasPrefix(path, ".well-known/") {
			c.JSON(http.StatusNotFound, gin.H{"error": "API endpoint not found"})
			return
		}

		if isSPARequest(path, distFS) {
			// Without any user only the initial admin setup is useful, and redirecting here saves the SPA a round trip to find out
			if path == "" || path == "login" {
				completed, err := isSetupCompleted(c.Request.Context())
				if err != nil {
					slog.WarnContext(c.Request.Context(), "Failed to check whether the initial admin setup is completed", slog.Any("error", err))
				} else if !completed {
					c.Redirect(http.StatusFound, "/signup/setup")
					return
				}
			}

			// Chat apps read the link preview from the served page, which works just as well for people without it
			var previewTags string
			appName, err := getAppName(c.Request.Context())
			if err != nil {
				slog.WarnContext(c.Request.Context(), "Failed to load the app name for the link preview", slog.Any("error", err))
			} else {
				previewTags = linkPreviewTags(linkPreviewTexts, path, c.GetHeader("Accept-Language"), appName)
			}

			// Do not cache the HTML shell, as it embeds a per-request nonce
			c.Header("Content-Type", "text/html; charset=utf-8")
			c.Header("Cache-Control", "no-store")
			c.Status(http.StatusOK)
			err = writeIndex(c.Writer, middleware.GetCSPNonce(c), previewTags)
			if err != nil {
				_ = c.Error(fmt.Errorf("failed to write index.html file: %w", err))
			}
			return
		}

		// Serve other static assets with caching
		c.Request.URL.Path = "/" + path
		fileServer.ServeHTTP(c.Writer, c.Request)
	}

	router.NoRoute(handler)

	return nil
}

func isSPARequest(path string, distFS fs.FS) bool {
	if path == "" {
		return true
	}

	for _, name := range []string{path, path + ".gz"} {
		_, err := fs.Stat(distFS, name)
		if err == nil {
			return false
		}
	}

	return true
}

// FileServerWithCaching wraps http.FileServer to add caching headers
type FileServerWithCaching struct {
	root                    http.FileSystem
	lastModified            time.Time
	lastModifiedHeaderValue string
	// unpacked keeps the assets that were served without compression by their path for a while, because unpacking one takes far longer than serving it
	unpacked sync.Map
}

func NewFileServerWithCaching(root http.FileSystem) *FileServerWithCaching {
	return &FileServerWithCaching{
		root:                    root,
		lastModified:            time.Now(),
		lastModifiedHeaderValue: time.Now().UTC().Format(http.TimeFormat),
	}
}

func (f *FileServerWithCaching) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// First, set cache headers
	// Check if the request is for an immutable asset
	if isImmutableAsset(r) {
		// Set the cache control header as immutable with a long expiration
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		// Check if the client has a cached version
		ifModifiedSince := r.Header.Get("If-Modified-Since")
		if ifModifiedSince != "" {
			ifModifiedSinceTime, err := time.Parse(http.TimeFormat, ifModifiedSince)
			if err == nil && f.lastModified.Before(ifModifiedSinceTime.Add(1*time.Second)) {
				// Client's cached version is up to date
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}

		// Cache other assets for up to 24 hours, but set Last-Modified too
		w.Header().Set("Last-Modified", f.lastModifiedHeaderValue)
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}

	// The build creates a gzip and a Brotli version of every asset with a precompressed extension
	_, ok := precompressedExtensions[path.Ext(r.URL.Path)]
	if ok {
		// Add a "Vary" with "Accept-Encoding" so CDNs are aware that content is pre-compressed
		w.Header().Add("Vary", "Accept-Encoding")

		// Set the content type explicitly, because the compressed path and the unpacked content don't reveal it
		ct := mime.TypeByExtension(path.Ext(r.URL.Path))
		if ct != "" {
			w.Header().Set("Content-Type", ct)
		}

		// Select the encoding if any
		ext, ce := selectEncoding(r)
		if ext != "" {
			// Make the serve return the encoded content
			w.Header().Set("Content-Encoding", ce)
			r.URL.Path += "." + ext
		} else if r.URL.Path != "/index.html" {
			// A client that accepts neither encoding gets the unpacked asset, but index.html is left to the file server, which redirects to the page that gets a nonce
			f.serveUnpacked(w, r)
			return
		}
	}

	http.FileServer(f.root).ServeHTTP(w, r)
}

func (f *FileServerWithCaching) serveUnpacked(w http.ResponseWriter, r *http.Request) {
	assetPath := r.URL.Path
	content, ok := f.unpacked.Load(assetPath)
	if !ok {
		file, err := f.root.Open(assetPath + ".gz")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer file.Close()

		reader, err := gzip.NewReader(file)
		if err != nil {
			http.Error(w, "Failed to read the asset", http.StatusInternalServerError)
			return
		}
		content, err = io.ReadAll(reader)
		if err != nil {
			http.Error(w, "Failed to read the asset", http.StatusInternalServerError)
			return
		}
		f.unpacked.Store(assetPath, content)

		// Hardly any client needs unpacked assets, so they don't stay in memory for good
		time.AfterFunc(10*time.Minute, func() { f.unpacked.Delete(assetPath) })
	}

	// Gin starts the response of an unmatched route with a 404
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content.([]byte))
}

func selectEncoding(r *http.Request) (ext string, contentEnc string) {
	// Check which available encoding the client prefers
	acceptEncoding := r.Header.Get("Accept-Encoding")
	if acceptEncoding == "" {
		return "", ""
	}

	// Header can have multiple encodings with optional quality values, e.g. "gzip;q=1.0, br;q=0.8, *;q=0.5"
	brWeight, gzipWeight, wildcardWeight := -1.0, -1.0, -1.0
	for part := range strings.SplitSeq(acceptEncoding, ",") {
		codingAndParams := strings.Split(part, ";")
		coding := strings.ToLower(strings.TrimSpace(codingAndParams[0]))
		weight := 1.0

		for _, param := range codingAndParams[1:] {
			key, value, found := strings.Cut(param, "=")
			if !found || !strings.EqualFold(strings.TrimSpace(key), "q") {
				continue
			}

			// Parse the quality value
			parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil || parsed < 0 || parsed > 1 {
				weight = 0
				break
			}
			weight = parsed
		}

		switch coding {
		case "br":
			brWeight = weight
		case "gzip":
			gzipWeight = weight
		case "*":
			wildcardWeight = weight
		}
	}

	// Apply the wildcard only to encodings the client did not name explicitly
	if brWeight < 0 {
		brWeight = wildcardWeight
	}
	if gzipWeight < 0 {
		gzipWeight = wildcardWeight
	}

	// Prefer brotli when both available encodings have the same quality
	if brWeight > 0 && brWeight >= gzipWeight {
		return "br", "br"
	}
	if gzipWeight > 0 {
		return "gz", "gzip"
	}

	return "", ""
}

func isImmutableAsset(r *http.Request) bool {
	switch {
	// Fonts
	case strings.HasPrefix(r.URL.Path, "/fonts/"):
		return true

	// Compiled SvelteKit assets
	case strings.HasPrefix(r.URL.Path, "/_app/immutable/"):
		return true

	default:
		return false
	}
}

package service

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/klauspost/compress/zstd"
)

// codexRequestContentEncoding is the encoding the official Codex client uses
// for Responses request bodies sent to the ChatGPT Codex backend.
const codexRequestContentEncoding = "zstd"

// codexRequestZstdEncoder is shared by all requests. EncodeAll is safe for
// concurrent use; SpeedDefault corresponds to zstd level 3, the level used by
// the official Codex client.
var codexRequestZstdEncoder = sync.OnceValues(func() (*zstd.Encoder, error) {
	return zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedDefault), zstd.WithEncoderConcurrency(1), zstd.WithWindowSize(1<<20))
})

var codexRequestCompressionSlots = make(chan struct{}, 4)

// codexResponsesEndpoint is the parsed form of chatgptCodexURL.
var codexResponsesEndpoint = sync.OnceValue(func() *url.URL {
	parsed, err := url.Parse(chatgptCodexURL)
	if err != nil {
		panic(fmt.Sprintf("invalid chatgptCodexURL %q: %v", chatgptCodexURL, err))
	}
	return parsed
})

// isCodexResponsesUpstreamRequest reports whether req targets the ChatGPT Codex
// Responses endpoint itself. Sub-paths such as /compact are left unchanged.
func isCodexResponsesUpstreamRequest(req *http.Request) bool {
	if req == nil || req.URL == nil || req.Method != http.MethodPost {
		return false
	}
	endpoint := codexResponsesEndpoint()
	return strings.EqualFold(req.URL.Scheme, endpoint.Scheme) &&
		strings.EqualFold(req.URL.Host, endpoint.Host) &&
		strings.TrimSuffix(req.URL.Path, "/") == endpoint.Path
}

// applyCodexRequestCompression compresses the final body of an upstream request
// to the ChatGPT Codex Responses endpoint with zstd when the account enables it,
// as the official Codex client does when signed in with ChatGPT. It must run
// after every step that reads or rewrites the request body. Requests that
// already carry a Content-Encoding, have no body, or target other endpoints are
// left unchanged.
func applyCodexRequestCompression(req *http.Request, account *Account) error {
	if !account.IsCodexRequestCompressionEnabled() || !isCodexResponsesUpstreamRequest(req) {
		return nil
	}
	if req.GetBody == nil {
		return nil
	}
	for key, values := range req.Header {
		if strings.EqualFold(key, "Content-Encoding") {
			for _, value := range values {
				if strings.TrimSpace(value) != "" {
					return nil
				}
			}
		}
	}

	// Compression is optional. Busy encoders and unknown/oversized lengths use
	// the original JSON, never an unbounded copy or a second network attempt.
	select {
	case codexRequestCompressionSlots <- struct{}{}:
	default:
		return nil
	}
	defer func() { <-codexRequestCompressionSlots }()
	body, release, err := httputil.ReadReplayableCompressionBody(req, 64<<20)
	defer release()
	if err != nil {
		if errors.Is(err, httputil.ErrRequestBodyMemoryBudget) {
			return nil
		}
		return fmt.Errorf("read codex request body for compression: %w", err)
	}
	if len(body) == 0 {
		return nil
	}

	encoder, err := codexRequestZstdEncoder()
	if err != nil {
		return fmt.Errorf("create zstd encoder: %w", err)
	}
	capacity := encoder.MaxEncodedSize(len(body))
	if err := httputil.ReserveRequestBodyMemory(req.Context(), int64(capacity)); err != nil {
		return nil // Optional compression must not become an account failure.
	}
	// The encoded buffer (including GetBody replays) lives with the request's
	// existing scope, not just this encoder call or the first Body.Close.
	compressed := encoder.EncodeAll(body, make([]byte, 0, capacity))
	// Do not pin a worst-case (roughly raw-sized) backing array behind a tiny
	// compressed GetBody. Charge the overlap before right-sizing, then release
	// only the encoder destination's reservation.
	if err := httputil.ReserveRequestBodyMemory(req.Context(), int64(len(compressed))); err != nil {
		httputil.ReleaseRequestBodyMemory(req.Context(), int64(capacity))
		return nil
	}
	compact := make([]byte, len(compressed))
	copy(compact, compressed)
	compressed = compact
	httputil.ReleaseRequestBodyMemory(req.Context(), int64(capacity))

	if req.Body != nil {
		_ = req.Body.Close()
	}
	req.Body = io.NopCloser(bytes.NewReader(compressed))
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(compressed)), nil
	}
	req.ContentLength = int64(len(compressed))
	for key := range req.Header {
		if strings.EqualFold(key, "Content-Length") || strings.EqualFold(key, "Content-Encoding") {
			delete(req.Header, key)
		}
	}
	req.Header.Set("Content-Encoding", codexRequestContentEncoding)
	return nil
}

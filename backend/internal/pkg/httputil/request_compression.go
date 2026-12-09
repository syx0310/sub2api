package httputil

import (
	"fmt"
	"io"
	"net/http"
)

// ReadReplayableCompressionBody copies only a known, bounded body. The caller
// releases its temporary reservation after encoding; the original is untouched.
func ReadReplayableCompressionBody(req *http.Request, maxBytes int64) ([]byte, func(), error) {
	noop := func() {}
	if req == nil || req.GetBody == nil || req.ContentLength <= 0 || req.ContentLength > maxBytes {
		return nil, noop, nil
	}
	ctx, release := WithRequestBodyMemoryScope(req.Context())
	if err := ReserveRequestBodyMemory(ctx, req.ContentLength+1); err != nil {
		release()
		return nil, noop, err
	}
	r, err := req.GetBody()
	if err != nil {
		release()
		return nil, noop, err
	}
	defer func() { _ = r.Close() }()
	buf := make([]byte, req.ContentLength+1)
	n, err := io.ReadFull(r, buf)
	if n != int(req.ContentLength) || (err != io.EOF && err != io.ErrUnexpectedEOF) {
		release()
		return nil, noop, fmt.Errorf("compression body length differs from ContentLength")
	}
	return buf[:n], release, nil
}

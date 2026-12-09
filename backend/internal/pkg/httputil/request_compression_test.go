package httputil

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCompressionCopyIsBoundedAndTemporary(t *testing.T) {
	budget := NewBodyMemoryBudget(32)
	ctx, release := WithRequestBodyMemoryBudget(context.Background(), budget)
	defer release()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://example.com", strings.NewReader("{}"))
	require.NoError(t, err)
	body, done, err := ReadReplayableCompressionBody(req, 16)
	require.NoError(t, err)
	require.Equal(t, "{}", string(body))
	require.Equal(t, int64(3), budget.used)
	done()
	require.Zero(t, budget.used)
	req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(strings.Repeat("a", 1024))), nil }
	_, done, err = ReadReplayableCompressionBody(req, 16)
	require.Error(t, err)
	done()
	require.Zero(t, budget.used)
	req.ContentLength = -1
	body, done, err = ReadReplayableCompressionBody(req, 16)
	require.NoError(t, err)
	done()
	require.Nil(t, body)
	require.Zero(t, budget.used)
}

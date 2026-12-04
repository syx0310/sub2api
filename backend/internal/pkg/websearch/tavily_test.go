package websearch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTavilyProvider_Name(t *testing.T) {
	p := NewTavilyProvider("key", nil)
	require.Equal(t, "tavily", p.Name())

	hikari := NewTavilyHikariProvider("key", "https://hikari.example.com/api/tavily", nil)
	require.Equal(t, "tavily_hikari", hikari.Name())
}

func TestTavilyProvider_Search_SendsBearerAuth(t *testing.T) {
	var seen http.Request
	var seenBody []byte
	resp := `{"results":[{"url":"https://go.dev","title":"Go","content":"Go programming language","score":0.95}]}`
	p := NewTavilyProvider("tvly-test-key", exaTestClient(http.StatusOK, resp, &seen, &seenBody))

	out, err := p.Search(context.Background(), SearchRequest{Query: "golang", MaxResults: 3})

	require.NoError(t, err)
	require.Equal(t, http.MethodPost, seen.Method)
	require.Equal(t, tavilySearchEndpoint, seen.URL.String())
	require.Equal(t, "Bearer tvly-test-key", seen.Header.Get("Authorization"))
	require.Equal(t, "application/json", seen.Header.Get("Content-Type"))
	var body map[string]any
	require.NoError(t, json.Unmarshal(seenBody, &body))
	require.Equal(t, map[string]any{
		"query":        "golang",
		"max_results":  float64(3),
		"search_depth": "basic",
	}, body, "the API key must travel in the Authorization header, not the request body")

	require.Equal(t, []SearchResult{
		{URL: "https://go.dev", Title: "Go", Snippet: "Go programming language"},
	}, out.Results)
}

func TestTavilyProvider_Search_ReportsUpstreamStatus(t *testing.T) {
	var seen http.Request
	var seenBody []byte
	p := NewTavilyProvider("bad-key", exaTestClient(http.StatusUnauthorized, `{"detail":{"error":"Unauthorized"}}`, &seen, &seenBody))

	_, err := p.Search(context.Background(), SearchRequest{Query: "golang"})

	require.ErrorContains(t, err, "tavily: status 401")
}

func TestTavilyProvider_Search_CustomBaseURLUsesBearer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/search", r.URL.Path)
		require.Equal(t, "Bearer tvly-official", r.Header.Get("Authorization"))

		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.NotContains(t, body, "api_key")
		require.Equal(t, "golang", body["query"])
		require.Equal(t, float64(3), body["max_results"])

		_ = json.NewEncoder(w).Encode(map[string]any{
			"query": "golang",
			"results": []map[string]any{{
				"url":     "https://go.dev",
				"title":   "Go",
				"content": "Go programming language",
				"score":   0.95,
			}},
		})
	}))
	defer srv.Close()

	p := NewTavilyProviderWithBaseURL("tvly-official", srv.URL, srv.Client())
	resp, err := p.Search(context.Background(), SearchRequest{Query: "golang", MaxResults: 3})
	require.NoError(t, err)
	require.Equal(t, "golang", resp.Query)
	require.Len(t, resp.Results, 1)
	require.Equal(t, "Go programming language", resp.Results[0].Snippet)
}

func TestTavilyHikariProvider_Search_UsesBearerAndOmitsBodyAPIKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/api/tavily/search", r.URL.Path)
		require.Equal(t, "Bearer th-test-token", r.Header.Get("Authorization"))

		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.NotContains(t, body, "api_key")
		require.Equal(t, "hikari query", body["query"])

		_ = json.NewEncoder(w).Encode(map[string]any{
			"query": "hikari query",
			"results": []map[string]any{{
				"url":            "https://example.com",
				"title":          "Example",
				"content":        "Hikari result",
				"published_date": "2026-07-08",
				"score":          "0.98",
			}},
		})
	}))
	defer srv.Close()

	p := NewTavilyHikariProvider("th-test-token", srv.URL+"/api/tavily", srv.Client())
	resp, err := p.Search(context.Background(), SearchRequest{Query: "hikari query"})
	require.NoError(t, err)
	require.Equal(t, "hikari query", resp.Query)
	require.Len(t, resp.Results, 1)
	require.Equal(t, "Hikari result", resp.Results[0].Snippet)
	require.Equal(t, "2026-07-08", resp.Results[0].PageAge)
}

func TestTavilyHikariProvider_Search_RequiresCustomBaseURL(t *testing.T) {
	p := NewTavilyHikariProvider("th-test-token", "", nil)
	_, err := p.Search(context.Background(), SearchRequest{Query: "q"})
	require.ErrorContains(t, err, "Hikari provider requires api_base_url")
}

func TestTavilySearchURLFromBase(t *testing.T) {
	endpoint, err := tavilySearchURLFromBase("https://hikari.example.com/api/tavily")
	require.NoError(t, err)
	require.Equal(t, "https://hikari.example.com/api/tavily/search", endpoint)

	endpoint, err = tavilySearchURLFromBase("https://hikari.example.com/api/tavily/search")
	require.NoError(t, err)
	require.Equal(t, "https://hikari.example.com/api/tavily/search", endpoint)

	endpoint, err = tavilySearchURLFromBase("https://hikari.example.com/prefix/api/tavily/search/")
	require.NoError(t, err)
	require.Equal(t, "https://hikari.example.com/prefix/api/tavily/search", endpoint)

	_, err = tavilySearchURLFromBase("ftp://hikari.example.com/api/tavily")
	require.ErrorContains(t, err, "http or https")
}

func TestTavilyHikariSearchURLFromBase(t *testing.T) {
	endpoint, err := tavilyHikariSearchURLFromBase("https://hikari.example.com/api/tavily")
	require.NoError(t, err)
	require.Equal(t, "https://hikari.example.com/api/tavily/search", endpoint)

	endpoint, err = tavilyHikariSearchURLFromBase("https://hikari.example.com/api/tavily/search")
	require.NoError(t, err)
	require.Equal(t, "https://hikari.example.com/api/tavily/search", endpoint)

	_, err = tavilyHikariSearchURLFromBase("http://192.168.10.23:3012/mcp")
	require.ErrorContains(t, err, "not MCP /mcp")

	_, err = tavilyHikariSearchURLFromBase("https://hikari.example.com/prefix/mcp")
	require.ErrorContains(t, err, "not MCP /mcp")
}

func TestTavilyProvider_Search_ResponseParsing(t *testing.T) {
	rawResp := `{"query":"golang","results":[{"url":"https://go.dev","title":"Go","content":"Go programming language","score":"0.95"}]}`
	var resp tavilyResponse
	require.NoError(t, json.Unmarshal([]byte(rawResp), &resp))
	require.Equal(t, "golang", resp.Query)
	require.Len(t, resp.Results, 1)
	require.Equal(t, "https://go.dev", resp.Results[0].URL)
	require.Equal(t, "Go programming language", resp.Results[0].Content)

	// Verify mapping to SearchResult
	results := make([]SearchResult, 0, len(resp.Results))
	for _, r := range resp.Results {
		results = append(results, SearchResult{
			URL: r.URL, Title: r.Title, Snippet: firstNonEmptyString(r.Content, r.RawContent),
		})
	}
	require.Equal(t, "Go programming language", results[0].Snippet)
	require.Equal(t, "", results[0].PageAge)
}

func TestTavilyProvider_Search_EmptyResults(t *testing.T) {
	var resp tavilyResponse
	require.NoError(t, json.Unmarshal([]byte(`{"results":[]}`), &resp))
	require.Empty(t, resp.Results)
}

func TestTavilyProvider_Search_InvalidJSON(t *testing.T) {
	var resp tavilyResponse
	require.Error(t, json.Unmarshal([]byte("not json"), &resp))
}

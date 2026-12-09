//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	dbmigrations "github.com/Wei-Shaw/sub2api/migrations"
	"github.com/stretchr/testify/require"
)

func TestOllamaMonitorMigration243IsIdempotent(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	// The harness created this database in an isolated test container. All DDL
	// below rolls back; do not point this test at an application database.
	tx, err := integrationDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	for _, table := range []string{"channel_monitors", "channel_monitor_request_templates"} {
		_, err := tx.ExecContext(ctx, "ALTER TABLE "+table+" DROP CONSTRAINT IF EXISTS "+table+"_provider_check")
		require.NoError(t, err)
		_, err = tx.ExecContext(ctx, "ALTER TABLE "+table+" ADD CONSTRAINT "+table+"_provider_check CHECK (provider IN ('openai','anthropic','gemini','grok','antigravity','kimi','zhipu','deepseek','minimax','opencode_go'))")
		require.NoError(t, err)
	}
	body, err := dbmigrations.FS.ReadFile("243_ollama_cloud_channel_monitor_provider.sql")
	require.NoError(t, err)
	for i := 0; i < 2; i++ {
		_, err = tx.ExecContext(ctx, string(body))
		require.NoError(t, err)
		for _, table := range []string{"channel_monitors", "channel_monitor_request_templates"} {
			var definition string
			require.NoError(t, tx.QueryRowContext(ctx, "SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid = $1::regclass AND conname = $2", table, table+"_provider_check").Scan(&definition))
			require.Contains(t, definition, "ollama_cloud")
		}
	}
	var forbidden int
	require.NoError(t, tx.QueryRowContext(ctx, "SELECT count(*) FROM pg_constraint WHERE conname IN ('user_platform_quotas_platform_check','composite_model_routes_target_platform_check')").Scan(&forbidden))
	require.Zero(t, forbidden, "migration 243 must not undo migration 242")
}

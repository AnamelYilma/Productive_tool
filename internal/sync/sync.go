package sync

import (
	"context"
	"strings"

	"todo-calendar/internal/model"
	"todo-calendar/internal/store"
)

// Engine defines the contract for synchronizing local tasks with a remote backend.
type Engine interface {
	Sync(ctx context.Context, st *store.Store) (model.SyncResult, error)
}

// SupabaseEngine prepares future Supabase REST synchronization while running cleanly offline.
type SupabaseEngine struct{}

// NewSupabaseEngine constructs a new SupabaseEngine.
func NewSupabaseEngine() *SupabaseEngine {
	return &SupabaseEngine{}
}

// Sync checks configuration and reports honest offline or pending-setup status.
func (e *SupabaseEngine) Sync(ctx context.Context, st *store.Store) (model.SyncResult, error) {
	if err := ctx.Err(); err != nil {
		return model.SyncResult{}, err
	}

	settings, err := st.GetSettings()
	if err != nil {
		return model.SyncResult{}, err
	}
	lastSync, _ := st.GetMeta("last_sync_at")

	if strings.TrimSpace(settings.SupabaseURL) == "" || strings.TrimSpace(settings.SupabaseAnonKey) == "" {
		return model.SyncResult{
			Synced:     false,
			Message:    "Offline mode — configure Supabase URL and key in Settings to sync.",
			LastSyncAt: lastSync,
		}, nil
	}

	return model.SyncResult{
		Synced:     false,
		Message:    "Supabase sync configured; auth sign-in flow pending setup.",
		LastSyncAt: lastSync,
	}, nil
}

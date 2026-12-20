package ai

import (
	"context"

	"github.com/google/uuid"
	"lefit/backend/internal/common/apperr"
)

type MemoryJob struct {
	UserID  uint64 `json:"user_id"`
	ID      uint64 `json:"id"`
	Version uint64 `json:"version"`
	Consent uint64 `json:"consent"`
	Remove  bool   `json:"remove"`
}

func (c *Client) SyncMemory(ctx context.Context, j MemoryJob) error {
	var result struct {
		Applied bool `json:"applied"`
	}
	if err := c.postJSON(ctx, "/internal/v1/memories/sync", uuid.NewString(), j, &result); err != nil {
		return err
	}
	if !result.Applied {
		return apperr.ErrAIInvalidOutput
	}
	return nil
}

func (c *Client) PurgePrivate(ctx context.Context, uid uint64, threads []string) error {
	var result struct{ Verified bool }
	err := c.postJSON(ctx, "/internal/v1/memories/purge", uuid.NewString(), map[string]any{"user_id": uid, "threads": threads}, &result)
	if err != nil {
		return err
	}
	if !result.Verified {
		return apperr.ErrAIInvalidOutput
	}
	return nil
}

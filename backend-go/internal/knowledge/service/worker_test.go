package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"lefit/backend/internal/ai"
	"lefit/backend/internal/knowledge/model"
)

type fakeIndexClient struct {
	chunks  int
	err     error
	called  bool
	request ai.KnowledgeIndexRequest
}

func (f *fakeIndexClient) IndexKnowledge(_ context.Context, payload ai.KnowledgeIndexRequest) (int, error) {
	f.called = true
	f.request = payload
	return f.chunks, f.err
}

func TestWorkerIndexesClaimedTask(t *testing.T) {
	tags := "腿部,力量"
	publishedAt := time.Unix(1700000000, 0)
	repo := &fakeRepo{
		document: &model.Document{
			ID:         1,
			DocID:      "doc-1",
			Title:      "深蹲指南",
			SourceName: "squat.pdf",
			Tags:       &tags,
		},
		version: &model.Version{FileID: 7, PublishedAt: &publishedAt},
		claimTask: &model.Task{
			ID:          9,
			DocumentID:  1,
			DocID:       "doc-1",
			DocVersion:  1,
			Attempts:    1,
			MaxAttempts: 3,
		},
	}
	client := &fakeIndexClient{chunks: 3}
	worker := NewWorker(repo, client, WorkerOptions{WorkerID: "worker-1"}, nil)

	require.NoError(t, worker.ProcessOne(context.Background()))
	require.True(t, client.called)
	require.Equal(t, "doc-1", client.request.DocID)
	require.Equal(t, uint64(7), client.request.FileID)
	require.Equal(t, "深蹲指南", client.request.Title)
	require.Equal(t, tags, client.request.Tags)
	require.Equal(t, publishedAt.Unix(), client.request.PublishedAt)
	require.Equal(t, uint64(9), repo.succeededTaskID)
}

func TestWorkerMarksClaimedTaskRetryableOnShutdown(t *testing.T) {
	repo := &fakeRepo{
		document: &model.Document{ID: 1, DocID: "doc-1", Title: "title", SourceName: "a.txt"},
		version:  &model.Version{FileID: 7},
		claimTask: &model.Task{
			ID:          9,
			DocumentID:  1,
			DocID:       "doc-1",
			DocVersion:  1,
			Attempts:    1,
			MaxAttempts: 3,
		},
	}
	worker := NewWorker(repo, blockingIndexClient{}, WorkerOptions{WorkerID: "worker-1"}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(10 * time.Millisecond)
		cancel()
	}()

	require.NoError(t, worker.ProcessOne(ctx))
	require.Equal(t, uint64(9), repo.failedTaskID)
	require.NotNil(t, repo.failedRetryAt)
}

type blockingIndexClient struct{}

func (blockingIndexClient) IndexKnowledge(
	ctx context.Context,
	_ ai.KnowledgeIndexRequest,
) (int, error) {
	<-ctx.Done()
	return 0, ctx.Err()
}

func TestWorkerSchedulesRetryOnFailure(t *testing.T) {
	repo := &fakeRepo{
		document: &model.Document{ID: 1, DocID: "doc-1", Title: "title", SourceName: "a.txt"},
		version:  &model.Version{FileID: 7},
		claimTask: &model.Task{
			ID:          9,
			DocumentID:  1,
			DocID:       "doc-1",
			DocVersion:  1,
			Attempts:    1,
			MaxAttempts: 3,
		},
	}
	client := &fakeIndexClient{err: errors.New("embedding down")}
	worker := NewWorker(repo, client, WorkerOptions{WorkerID: "worker-1"}, nil)

	require.NoError(t, worker.ProcessOne(context.Background()))
	require.Equal(t, uint64(9), repo.failedTaskID)
	require.NotNil(t, repo.failedRetryAt)
	require.Contains(t, repo.failedMessage, "embedding down")
	require.Zero(t, repo.succeededTaskID)
}

func TestWorkerStopsRetryingAtMaxAttempts(t *testing.T) {
	repo := &fakeRepo{
		document: &model.Document{ID: 1, DocID: "doc-1", Title: "title", SourceName: "a.txt"},
		version:  &model.Version{FileID: 7},
		claimTask: &model.Task{
			ID:          9,
			DocumentID:  1,
			DocID:       "doc-1",
			DocVersion:  1,
			Attempts:    3,
			MaxAttempts: 3,
		},
	}
	client := &fakeIndexClient{chunks: 1}
	worker := NewWorker(repo, client, WorkerOptions{WorkerID: "worker-1"}, nil)

	require.NoError(t, worker.ProcessOne(context.Background()))
	require.False(t, client.called)
	require.Equal(t, uint64(9), repo.failedTaskID)
	require.Nil(t, repo.failedRetryAt)
}

func TestWorkerNoTaskIsNoop(t *testing.T) {
	worker := NewWorker(&fakeRepo{}, &fakeIndexClient{}, WorkerOptions{WorkerID: "worker-1"}, nil)

	require.NoError(t, worker.ProcessOne(context.Background()))
}

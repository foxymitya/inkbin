package scheduler

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/foxymitya/inkbin/internal/store"
)

func TestSchedulerPublishesDuePostsAndStopsCleanly(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "inkbin.db"))
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	defer st.Close()

	uid, err := st.CreateUser(ctx, store.User{
		Username:     "admin",
		Email:        "admin@example.com",
		PasswordHash: "hash",
	})
	if err != nil {
		t.Fatal(err)
	}

	past := time.Now().UTC().Add(-2 * time.Minute)
	future := time.Now().UTC().Add(2 * time.Hour)

	dueID, err := st.CreatePost(ctx, store.Post{
		Slug:        "due-post",
		Kind:        store.KindPost,
		Status:      store.StatusScheduled,
		Title:       "Due",
		AuthorID:    uid,
		PublishedAt: &past,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	futureID, err := st.CreatePost(ctx, store.Post{
		Slug:        "future-post",
		Kind:        store.KindPost,
		Status:      store.StatusScheduled,
		Title:       "Future",
		AuthorID:    uid,
		PublishedAt: &future,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	sched := New(st, 20*time.Millisecond, logger)

	done := make(chan struct{})
	go func() {
		sched.Run(ctx)
		close(done)
	}()

	time.Sleep(60 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("scheduler did not stop on context cancellation")
	}

	duePost, err := st.GetPostByID(context.Background(), dueID)
	if err != nil || duePost.Status != store.StatusPublished {
		t.Fatalf("expected due post to be published, got status=%q err=%v", duePost.Status, err)
	}
	futurePost, err := st.GetPostByID(context.Background(), futureID)
	if err != nil || futurePost.Status != store.StatusScheduled {
		t.Fatalf("expected future post to remain scheduled, got status=%q err=%v", futurePost.Status, err)
	}
}

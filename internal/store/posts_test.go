package store

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSlugNormalizationAndReserved(t *testing.T) {
	if got := NormalizeSlug("Привет, мир! Заметки о Go 1.27"); got != "privet-mir-zametki-o-go-127" {
		t.Fatalf("unexpected slug: %q", got)
	}
	for _, bad := range []string{"admin", "SETUP", "rss.xml", "search", "tag"} {
		if _, err := ValidateSlug(bad); !errors.Is(err, ErrReservedSlug) {
			t.Errorf("expected ErrReservedSlug for %q, got %v", bad, err)
		}
	}
	if _, err := ValidateSlug("!!!"); !errors.Is(err, ErrInvalidSlug) {
		t.Errorf("expected ErrInvalidSlug, got %v", err)
	}
}

func TestPostsCRUDTagsAndFTS5Search(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, filepath.Join(t.TempDir(), "inkbin.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	uid, err := st.CreateUser(ctx, User{
		Username:     "author",
		Email:        "author@example.com",
		PasswordHash: "hash",
		DisplayName:  "Author",
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	now := time.Now().UTC()
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)

	// Create published post
	id1, err := st.CreatePost(ctx, Post{
		Slug:        "Первый пост о Go",
		Kind:        KindPost,
		Status:      StatusPublished,
		Title:       "Первый пост о Go",
		BodyMD:      "Типографика и SQLite FTS5 работают быстро.",
		BodyHTML:    "<p>Типографика и SQLite FTS5 работают быстро.</p>",
		BodyPlain:   "Типографика и SQLite FTS5 работают быстро.",
		ReadingTime: 2,
		AuthorID:    uid,
		PublishedAt: &past,
	}, []string{"Go", "Типографика"})
	if err != nil {
		t.Fatalf("CreatePost 1: %v", err)
	}

	// Create draft post (should NOT appear in public FTS5 search)
	_, err = st.CreatePost(ctx, Post{
		Slug:      "secret-draft",
		Kind:      KindPost,
		Status:    StatusDraft,
		Title:     "Секретный черновик SQLite",
		BodyPlain: "Типографика в черновике",
		AuthorID:  uid,
	}, []string{"Go"})
	if err != nil {
		t.Fatalf("CreatePost draft: %v", err)
	}

	// Create scheduled post due now & one in future
	dueID, err := st.CreatePost(ctx, Post{
		Slug:        "due-scheduled",
		Kind:        KindPost,
		Status:      StatusScheduled,
		Title:       "Отложенный пост",
		BodyPlain:   "Скоро выйдет",
		AuthorID:    uid,
		PublishedAt: &past,
	}, nil)
	if err != nil {
		t.Fatalf("CreatePost due: %v", err)
	}
	futureID, err := st.CreatePost(ctx, Post{
		Slug:        "future-scheduled",
		Kind:        KindPost,
		Status:      StatusScheduled,
		Title:       "Будущий пост",
		BodyPlain:   "Выйдет позже",
		AuthorID:    uid,
		PublishedAt: &future,
	}, nil)
	if err != nil {
		t.Fatalf("CreatePost future: %v", err)
	}

	// Verify GetPostBySlug + tags
	got, err := st.GetPostBySlug(ctx, "pervyy-post-o-go")
	if err != nil {
		t.Fatalf("GetPostBySlug: %v", err)
	}
	if got.ID != id1 || len(got.Tags) != 2 {
		t.Fatalf("unexpected post or tags: id=%d tags=%+v", got.ID, got.Tags)
	}

	// Verify ListPosts by tag
	tagged, total, err := st.ListPosts(ctx, PostFilter{Kind: KindPost, Status: StatusPublished, TagSlug: "tipografika"})
	if err != nil || total != 1 || len(tagged) != 1 {
		t.Fatalf("ListPosts by tag: total=%d len=%d err=%v", total, len(tagged), err)
	}

	// Verify FTS5 search matches published post only, with snippet
	results, err := st.SearchPosts(ctx, "SQLite", 10, 0)
	if err != nil {
		t.Fatalf("SearchPosts: %v", err)
	}
	if len(results) != 1 || results[0].Post.ID != id1 || !strings.Contains(results[0].Snippet, "<mark>SQLite</mark>") {
		t.Fatalf("unexpected FTS5 results: %+v", results)
	}

	// Verify FTS5 handles punctuation safely without syntax error
	if _, err := st.SearchPosts(ctx, `"foo:bar-baz* (test)"`, 10, 0); err != nil {
		t.Fatalf("SearchPosts punctuation failed: %v", err)
	}

	// Verify FTS5 update trigger: update body_plain and check old term is gone, new term matches
	got.BodyPlain = "Обновлённый текст про WebP и OpenGraph"
	if err := st.UpdatePost(ctx, got, []string{"WebP"}); err != nil {
		t.Fatalf("UpdatePost: %v", err)
	}
	oldRes, err := st.SearchPosts(ctx, "SQLite", 10, 0)
	if err != nil || len(oldRes) != 0 {
		t.Fatalf("expected 0 results for old term after update, got %d err=%v", len(oldRes), err)
	}
	newRes, err := st.SearchPosts(ctx, "OpenGraph", 10, 0)
	if err != nil || len(newRes) != 1 || newRes[0].Post.ID != id1 {
		t.Fatalf("expected 1 result for new term after update, got %+v err=%v", newRes, err)
	}

	// Verify PublishDueScheduled
	publishedCount, err := st.PublishDueScheduled(ctx, now)
	if err != nil || publishedCount != 1 {
		t.Fatalf("PublishDueScheduled: count=%d err=%v", publishedCount, err)
	}
	duePost, _ := st.GetPostByID(ctx, dueID)
	futurePost, _ := st.GetPostByID(ctx, futureID)
	if duePost.Status != StatusPublished || futurePost.Status != StatusScheduled {
		t.Fatalf("unexpected statuses after PublishDueScheduled: due=%s future=%s", duePost.Status, futurePost.Status)
	}

	// Verify FTS5 delete trigger
	if err := st.DeletePost(ctx, id1); err != nil {
		t.Fatalf("DeletePost: %v", err)
	}
	delRes, err := st.SearchPosts(ctx, "OpenGraph", 10, 0)
	if err != nil || len(delRes) != 0 {
		t.Fatalf("expected 0 results after delete, got %d err=%v", len(delRes), err)
	}
}

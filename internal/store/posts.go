package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"strings"
	"time"
	"unicode"
)

// Post kinds and statuses.
const (
	KindPost = "post"
	KindPage = "page"

	StatusDraft     = "draft"
	StatusScheduled = "scheduled"
	StatusPublished = "published"
)

// ErrReservedSlug is returned when a slug collides with a built-in Inkbin route.
var ErrReservedSlug = errors.New("slug is reserved")

// ErrInvalidSlug is returned when a slug is empty or invalid after normalization.
var ErrInvalidSlug = errors.New("invalid slug")

var reservedSlugs = map[string]bool{
	"admin":       true,
	"setup":       true,
	"tag":         true,
	"tags":        true,
	"search":      true,
	"og":          true,
	"uploads":     true,
	"static":      true,
	"healthz":     true,
	"rss.xml":     true,
	"feed.json":   true,
	"sitemap.xml": true,
	"robots.txt":  true,
	"theme":       true,
	"api":         true,
	"login":       true,
	"logout":      true,
}

// Post represents a blog post or static page.
type Post struct {
	ID          int64
	Slug        string
	Kind        string
	Status      string
	Title       string
	Excerpt     string
	BodyMD      string
	BodyHTML    string
	BodyPlain   string
	Locale      string
	CoverImage  string
	ReadingTime int
	IsPinned    bool
	AuthorID    int64
	PublishedAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Tags        []Tag
}

// Tag represents a post tag.
type Tag struct {
	ID        int64
	Slug      string
	Name      string
	PostCount int
}

// PostFilter filters posts in ListPosts.
type PostFilter struct {
	Kind    string
	Status  string
	TagSlug string
	Limit   int
	Offset  int
}

// SearchResult wraps a matched Post with its FTS5 highlighted snippet.
type SearchResult struct {
	Post    Post
	Snippet string
}

var ruTranslit = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "yo",
	'ж': "zh", 'з': "z", 'и': "i", 'й': "y", 'к': "k", 'л': "l", 'м': "m",
	'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u",
	'ф': "f", 'х': "h", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "sch",
	'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya",
}

// NormalizeSlug converts a title or raw slug into a clean URL-safe ASCII slug,
// transliterating Russian Cyrillic characters.
func NormalizeSlug(raw string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if tr, ok := ruTranslit[r]; ok {
			b.WriteString(tr)
			prevDash = false
			continue
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
			continue
		}
		if r == '-' || r == '_' || unicode.IsSpace(r) {
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

// ValidateSlug normalizes and validates a slug against reserved routes.
func ValidateSlug(raw string) (string, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if reservedSlugs[trimmed] {
		return "", fmt.Errorf("%w: %q", ErrReservedSlug, trimmed)
	}
	slug := NormalizeSlug(raw)
	if slug == "" {
		return "", ErrInvalidSlug
	}
	if reservedSlugs[slug] {
		return "", fmt.Errorf("%w: %q", ErrReservedSlug, slug)
	}
	return slug, nil
}

// CreatePost inserts a post/page along with its tags atomically.
func (s *Store) CreatePost(ctx context.Context, p Post, tagNames []string) (int64, error) {
	slug, err := ValidateSlug(p.Slug)
	if err != nil {
		return 0, err
	}
	p.Slug = slug
	if p.Kind == "" {
		p.Kind = KindPost
	}
	if p.Status == "" {
		p.Status = StatusDraft
	}
	if p.ReadingTime < 1 {
		p.ReadingTime = 1
	}

	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin create post tx: %w", err)
	}

	const q = `
INSERT INTO posts (
	slug, kind, status, title, excerpt, body_md, body_html, body_plain,
	locale, cover_image, reading_time, is_pinned, author_id, published_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);`

	res, err := tx.ExecContext(ctx, q,
		p.Slug, p.Kind, p.Status, p.Title, p.Excerpt, p.BodyMD, p.BodyHTML, p.BodyPlain,
		p.Locale, p.CoverImage, p.ReadingTime, boolToInt(p.IsPinned), p.AuthorID, nullTime(p.PublishedAt),
	)
	if err != nil {
		_ = tx.Rollback()
		return 0, fmt.Errorf("insert post: %w", err)
	}
	postID, err := res.LastInsertId()
	if err != nil {
		_ = tx.Rollback()
		return 0, fmt.Errorf("post last insert id: %w", err)
	}

	if err := syncPostTagsTx(ctx, tx, postID, tagNames); err != nil {
		_ = tx.Rollback()
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit create post: %w", err)
	}
	return postID, nil
}

// UpdatePost updates an existing post/page and its tags atomically.
func (s *Store) UpdatePost(ctx context.Context, p Post, tagNames []string) error {
	slug, err := ValidateSlug(p.Slug)
	if err != nil {
		return err
	}
	p.Slug = slug
	if p.ReadingTime < 1 {
		p.ReadingTime = 1
	}

	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin update post tx: %w", err)
	}

	const q = `
UPDATE posts SET
	slug = ?, kind = ?, status = ?, title = ?, excerpt = ?, body_md = ?,
	body_html = ?, body_plain = ?, locale = ?, cover_image = ?,
	reading_time = ?, is_pinned = ?, published_at = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ?;`

	res, err := tx.ExecContext(ctx, q,
		p.Slug, p.Kind, p.Status, p.Title, p.Excerpt, p.BodyMD,
		p.BodyHTML, p.BodyPlain, p.Locale, p.CoverImage,
		p.ReadingTime, boolToInt(p.IsPinned), nullTime(p.PublishedAt), p.ID,
	)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("update post %d: %w", p.ID, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("update post rows affected: %w", err)
	}
	if affected == 0 {
		_ = tx.Rollback()
		return ErrNotFound
	}

	if err := syncPostTagsTx(ctx, tx, p.ID, tagNames); err != nil {
		_ = tx.Rollback()
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit update post: %w", err)
	}
	return nil
}

// DeletePost removes a post/page by ID.
func (s *Store) DeletePost(ctx context.Context, id int64) error {
	res, err := s.writeDB.ExecContext(ctx, `DELETE FROM posts WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete post %d: %w", id, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete post rows affected: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// GetPostByID fetches a post by ID along with its tags.
func (s *Store) GetPostByID(ctx context.Context, id int64) (Post, error) {
	return s.getPost(ctx, `WHERE id = ?`, id)
}

// GetPostBySlug fetches a post by slug along with its tags.
func (s *Store) GetPostBySlug(ctx context.Context, slug string) (Post, error) {
	return s.getPost(ctx, `WHERE slug = ?`, slug)
}

func (s *Store) getPost(ctx context.Context, where string, arg any) (Post, error) {
	q := `
SELECT id, slug, kind, status, title, excerpt, body_md, body_html, body_plain,
       locale, cover_image, reading_time, is_pinned, author_id, published_at, created_at, updated_at
FROM posts ` + where + ` LIMIT 1;`

	p, err := scanPost(s.readDB.QueryRowContext(ctx, q, arg))
	if errors.Is(err, sql.ErrNoRows) {
		return Post{}, ErrNotFound
	}
	if err != nil {
		return Post{}, fmt.Errorf("get post: %w", err)
	}
	tags, err := s.getTagsForPost(ctx, p.ID)
	if err != nil {
		return Post{}, err
	}
	p.Tags = tags
	return p, nil
}

// ListPosts returns filtered posts and the total matching count for pagination.
func (s *Store) ListPosts(ctx context.Context, f PostFilter) ([]Post, int, error) {
	var where []string
	var args []any
	join := ""

	if f.Kind != "" {
		where = append(where, "p.kind = ?")
		args = append(args, f.Kind)
	}
	if f.Status != "" {
		where = append(where, "p.status = ?")
		args = append(args, f.Status)
	}
	if f.TagSlug != "" {
		join = "JOIN post_tags pt ON pt.post_id = p.id JOIN tags t ON t.id = pt.tag_id"
		where = append(where, "t.slug = ?")
		args = append(args, f.TagSlug)
	}

	whereSQL := ""
	if len(where) > 0 {
		whereSQL = "WHERE " + strings.Join(where, " AND ")
	}

	var total int
	countQ := fmt.Sprintf(`SELECT COUNT(*) FROM posts p %s %s;`, join, whereSQL)
	if err := s.readDB.QueryRowContext(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count posts: %w", err)
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 20
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}

	listQ := fmt.Sprintf(`
SELECT p.id, p.slug, p.kind, p.status, p.title, p.excerpt, p.body_md, p.body_html, p.body_plain,
       p.locale, p.cover_image, p.reading_time, p.is_pinned, p.author_id, p.published_at, p.created_at, p.updated_at
FROM posts p %s %s
ORDER BY p.is_pinned DESC, COALESCE(p.published_at, p.created_at) DESC, p.id DESC
LIMIT ? OFFSET ?;`, join, whereSQL)

	listArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.readDB.QueryContext(ctx, listQ, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list posts: %w", err)
	}
	defer rows.Close()

	var posts []Post
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan post: %w", err)
		}
		posts = append(posts, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate posts: %w", err)
	}

	for i := range posts {
		tags, err := s.getTagsForPost(ctx, posts[i].ID)
		if err != nil {
			return nil, 0, err
		}
		posts[i].Tags = tags
	}
	return posts, total, nil
}

// SearchPosts performs full-text search over published posts using SQLite FTS5.
func (s *Store) SearchPosts(ctx context.Context, rawQuery string, limit, offset int) ([]SearchResult, error) {
	ftsQuery := buildFTSQuery(rawQuery)
	if ftsQuery == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}

	const (
		markStart = "\x01"
		markEnd   = "\x02"
	)
	const q = `
SELECT p.id, p.slug, p.kind, p.status, p.title, p.excerpt, p.body_md, p.body_html, p.body_plain,
       p.locale, p.cover_image, p.reading_time, p.is_pinned, p.author_id, p.published_at, p.created_at, p.updated_at,
       snippet(posts_fts, 1, ?, ?, '…', 24)
FROM posts_fts
JOIN posts p ON p.id = posts_fts.rowid
WHERE posts_fts MATCH ? AND p.status = 'published' AND p.kind = 'post'
ORDER BY bm25(posts_fts, 5.0, 1.0), p.published_at DESC
LIMIT ? OFFSET ?;`

	rows, err := s.readDB.QueryContext(ctx, q, markStart, markEnd, ftsQuery, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("search posts: %w", err)
	}
	defer rows.Close()

	var results []SearchResult
	for rows.Next() {
		var p Post
		var pinned int
		var pubAt sql.NullTime
		var snippet string
		err := rows.Scan(
			&p.ID, &p.Slug, &p.Kind, &p.Status, &p.Title, &p.Excerpt, &p.BodyMD, &p.BodyHTML, &p.BodyPlain,
			&p.Locale, &p.CoverImage, &p.ReadingTime, &pinned, &p.AuthorID, &pubAt, &p.CreatedAt, &p.UpdatedAt,
			&snippet,
		)
		if err != nil {
			return nil, fmt.Errorf("scan search result: %w", err)
		}
		p.IsPinned = pinned != 0
		if pubAt.Valid {
			t := pubAt.Time
			p.PublishedAt = &t
		}
		// Escape raw text before injecting <mark> tags to prevent Stored XSS.
		safeSnippet := html.EscapeString(snippet)
		safeSnippet = strings.ReplaceAll(safeSnippet, markStart, "<mark>")
		safeSnippet = strings.ReplaceAll(safeSnippet, markEnd, "</mark>")
		results = append(results, SearchResult{Post: p, Snippet: safeSnippet})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate search results: %w", err)
	}
	return results, nil
}

// ListTags returns all tags ordered by name with associated post counts.
func (s *Store) ListTags(ctx context.Context, onlyPublished bool) ([]Tag, error) {
	q := `
SELECT t.id, t.slug, t.name, COUNT(p.id) AS post_count
FROM tags t
LEFT JOIN post_tags pt ON pt.tag_id = t.id
LEFT JOIN posts p ON p.id = pt.post_id AND p.kind = 'post'`
	if onlyPublished {
		q += ` AND p.status = 'published'`
	}
	q += `
GROUP BY t.id
HAVING post_count > 0
ORDER BY t.name ASC;`

	rows, err := s.readDB.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list tags: %w", err)
	}
	defer rows.Close()

	var tags []Tag
	for rows.Next() {
		var tg Tag
		if err := rows.Scan(&tg.ID, &tg.Slug, &tg.Name, &tg.PostCount); err != nil {
			return nil, fmt.Errorf("scan tag: %w", err)
		}
		tags = append(tags, tg)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tags: %w", err)
	}
	return tags, nil
}

// PublishDueScheduled transitions scheduled posts whose published_at <= now to published.
func (s *Store) PublishDueScheduled(ctx context.Context, now time.Time) (int64, error) {
	const q = `
UPDATE posts
SET status = 'published', updated_at = CURRENT_TIMESTAMP
WHERE status = 'scheduled' AND published_at IS NOT NULL AND published_at <= ?;`
	res, err := s.writeDB.ExecContext(ctx, q, now.UTC())
	if err != nil {
		return 0, fmt.Errorf("publish due scheduled posts: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("rows affected: %w", err)
	}
	return n, nil
}

func (s *Store) getTagsForPost(ctx context.Context, postID int64) ([]Tag, error) {
	const q = `
SELECT t.id, t.slug, t.name
FROM tags t
JOIN post_tags pt ON pt.tag_id = t.id
WHERE pt.post_id = ?
ORDER BY t.name ASC;`
	rows, err := s.readDB.QueryContext(ctx, q, postID)
	if err != nil {
		return nil, fmt.Errorf("get tags for post %d: %w", postID, err)
	}
	defer rows.Close()

	var tags []Tag
	for rows.Next() {
		var tg Tag
		if err := rows.Scan(&tg.ID, &tg.Slug, &tg.Name); err != nil {
			return nil, fmt.Errorf("scan post tag: %w", err)
		}
		tags = append(tags, tg)
	}
	return tags, rows.Err()
}

func syncPostTagsTx(ctx context.Context, tx *sql.Tx, postID int64, tagNames []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM post_tags WHERE post_id = ?`, postID); err != nil {
		return fmt.Errorf("clear post tags: %w", err)
	}

	seen := make(map[string]bool)
	for _, raw := range tagNames {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		slug := NormalizeSlug(name)
		if slug == "" || seen[slug] {
			continue
		}
		seen[slug] = true

		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO tags (slug, name) VALUES (?, ?)`, slug, name); err != nil {
			return fmt.Errorf("insert tag %q: %w", name, err)
		}
		var tagID int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM tags WHERE slug = ?`, slug).Scan(&tagID); err != nil {
			return fmt.Errorf("select tag %q: %w", slug, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO post_tags (post_id, tag_id) VALUES (?, ?)`, postID, tagID); err != nil {
			return fmt.Errorf("link post tag: %w", err)
		}
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanPost(sc rowScanner) (Post, error) {
	var p Post
	var pinned int
	var pubAt sql.NullTime
	err := sc.Scan(
		&p.ID, &p.Slug, &p.Kind, &p.Status, &p.Title, &p.Excerpt, &p.BodyMD, &p.BodyHTML, &p.BodyPlain,
		&p.Locale, &p.CoverImage, &p.ReadingTime, &pinned, &p.AuthorID, &pubAt, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return Post{}, err
	}
	p.IsPinned = pinned != 0
	if pubAt.Valid {
		t := pubAt.Time
		p.PublishedAt = &t
	}
	return p, nil
}

// buildFTSQuery turns arbitrary user input into a safe, bounded FTS5 prefix-match query.
func buildFTSQuery(raw string) string {
	const maxTokens = 12
	var tokens []string
	var cur strings.Builder
	for _, r := range raw {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
		} else if cur.Len() > 0 {
			tokens = append(tokens, `"`+cur.String()+`"*`)
			cur.Reset()
			if len(tokens) >= maxTokens {
				break
			}
		}
	}
	if cur.Len() > 0 && len(tokens) < maxTokens {
		tokens = append(tokens, `"`+cur.String()+`"*`)
	}
	return strings.Join(tokens, " ")
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullTime(t *time.Time) sql.NullTime {
	if t == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: t.UTC(), Valid: true}
}

package feeds

import (
	"encoding/json"
	"encoding/xml"
	"strings"
	"testing"
	"time"

	"github.com/foxymitya/inkbin/internal/store"
)

func TestFeedsAndSitemap(t *testing.T) {
	now := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
	meta := SiteMeta{
		Title:       "Inkbin Blog",
		Description: "Personal notes",
		BaseURL:     "https://blog.example.com/",
		Locale:      "ru",
	}
	posts := []store.Post{
		{
			ID:          1,
			Slug:        "hello-world",
			Title:       "Привет, мир",
			Excerpt:     "Короткий анонс",
			BodyHTML:    "<p>Текст «поста»</p>",
			PublishedAt: &now,
			CreatedAt:   now,
			UpdatedAt:   now,
			Tags:        []store.Tag{{Slug: "go", Name: "Go"}},
		},
	}
	pages := []store.Post{
		{Slug: "about", Title: "О себе", UpdatedAt: now},
	}
	tags := []store.Tag{{Slug: "go", Name: "Go", PostCount: 1}}

	// RSS 2.0
	rssBytes, err := BuildRSS(meta, posts)
	if err != nil {
		t.Fatalf("BuildRSS: %v", err)
	}
	var parsedRSS rssDocument
	if err := xml.Unmarshal(rssBytes, &parsedRSS); err != nil {
		t.Fatalf("invalid RSS XML: %v\n%s", err, rssBytes)
	}
	if parsedRSS.Version != "2.0" || len(parsedRSS.Channel.Items) != 1 || parsedRSS.Channel.Items[0].Link != "https://blog.example.com/hello-world" {
		t.Fatalf("unexpected RSS content: %+v", parsedRSS)
	}

	// JSON Feed 1.1
	jsonBytes, err := BuildJSONFeed(meta, posts)
	if err != nil {
		t.Fatalf("BuildJSONFeed: %v", err)
	}
	var parsedJSON jsonFeedDoc
	if err := json.Unmarshal(jsonBytes, &parsedJSON); err != nil {
		t.Fatalf("invalid JSON Feed: %v", err)
	}
	if parsedJSON.Version != "https://jsonfeed.org/version/1.1" || len(parsedJSON.Items) != 1 || parsedJSON.Items[0].URL != "https://blog.example.com/hello-world" {
		t.Fatalf("unexpected JSON Feed: %+v", parsedJSON)
	}

	// Sitemap XML
	smBytes, err := BuildSitemap(meta, posts, pages, tags)
	if err != nil {
		t.Fatalf("BuildSitemap: %v", err)
	}
	var parsedSM sitemapURLSet
	if err := xml.Unmarshal(smBytes, &parsedSM); err != nil {
		t.Fatalf("invalid Sitemap XML: %v", err)
	}
	// home + 1 post + 1 page + 1 tag = 4 URLs
	if len(parsedSM.URLs) != 4 {
		t.Fatalf("expected 4 sitemap URLs, got %d: %+v", len(parsedSM.URLs), parsedSM.URLs)
	}

	// robots.txt
	robots := string(BuildRobots(meta))
	if !strings.Contains(robots, "Disallow: /admin") || !strings.Contains(robots, "Sitemap: https://blog.example.com/sitemap.xml") {
		t.Fatalf("unexpected robots.txt:\n%s", robots)
	}
}

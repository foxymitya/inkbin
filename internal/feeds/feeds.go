package feeds

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"strings"
	"time"

	"github.com/foxymitya/inkbin/internal/config"
	"github.com/foxymitya/inkbin/internal/store"
)

// SiteMeta holds blog metadata needed to render feeds and sitemaps.
type SiteMeta struct {
	Title       string
	Description string
	BaseURL     string
	Locale      string
}

func (m SiteMeta) baseURL() string {
	return strings.TrimRight(m.BaseURL, "/")
}

// ComputeETag returns a weak ETag for response payload bytes.
func ComputeETag(payload []byte) string {
	sum := sha256.Sum256(payload)
	return `W/"` + hex.EncodeToString(sum[:8]) + `"`
}

// --- RSS 2.0 ---

type rssDocument struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	AtomNS  string     `xml:"xmlns:atom,attr"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title         string     `xml:"title"`
	Link          string     `xml:"link"`
	Description   string     `xml:"description"`
	Language      string     `xml:"language,omitempty"`
	Generator     string     `xml:"generator,omitempty"`
	LastBuildDate string     `xml:"lastBuildDate,omitempty"`
	AtomLink      rssAtomRef `xml:"atom:link"`
	Items         []rssItem  `xml:"item"`
}

type rssAtomRef struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
	Type string `xml:"type,attr"`
}

type rssItem struct {
	Title       string   `xml:"title"`
	Link        string   `xml:"link"`
	GUID        rssGUID  `xml:"guid"`
	PubDate     string   `xml:"pubDate,omitempty"`
	Description string   `xml:"description"`
	Categories  []string `xml:"category,omitempty"`
}

type rssGUID struct {
	IsPermaLink bool   `xml:"isPermaLink,attr"`
	Value       string `xml:",chardata"`
}

// BuildRSS generates a valid RSS 2.0 XML document for published posts.
func BuildRSS(meta SiteMeta, posts []store.Post) ([]byte, error) {
	base := meta.baseURL()
	items := make([]rssItem, 0, len(posts))
	var latest time.Time

	for _, p := range posts {
		pubTime := p.CreatedAt
		if p.PublishedAt != nil {
			pubTime = *p.PublishedAt
		}
		if pubTime.After(latest) {
			latest = pubTime
		}
		link := base + "/" + p.Slug
		cats := make([]string, 0, len(p.Tags))
		for _, tg := range p.Tags {
			cats = append(cats, tg.Name)
		}
		desc := p.BodyHTML
		if desc == "" {
			desc = p.Excerpt
		}
		items = append(items, rssItem{
			Title:       p.Title,
			Link:        link,
			GUID:        rssGUID{IsPermaLink: true, Value: link},
			PubDate:     pubTime.UTC().Format(time.RFC1123Z),
			Description: desc,
			Categories:  cats,
		})
	}

	doc := rssDocument{
		Version: "2.0",
		AtomNS:  "http://www.w3.org/2005/Atom",
		Channel: rssChannel{
			Title:       meta.Title,
			Link:        base + "/",
			Description: meta.Description,
			Language:    meta.Locale,
			Generator:   fmt.Sprintf("Inkbin (%s)", config.ProjectURL),
			AtomLink: rssAtomRef{
				Href: base + "/rss.xml",
				Rel:  "self",
				Type: "application/rss+xml",
			},
			Items: items,
		},
	}
	if !latest.IsZero() {
		doc.Channel.LastBuildDate = latest.UTC().Format(time.RFC1123Z)
	}

	body, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal rss: %w", err)
	}
	return append([]byte(xml.Header), body...), nil
}

// --- JSON Feed 1.1 ---

type jsonFeedDoc struct {
	Version     string         `json:"version"`
	Title       string         `json:"title"`
	HomePageURL string         `json:"home_page_url"`
	FeedURL     string         `json:"feed_url"`
	Description string         `json:"description,omitempty"`
	Language    string         `json:"language,omitempty"`
	Items       []jsonFeedItem `json:"items"`
}

type jsonFeedItem struct {
	ID            string   `json:"id"`
	URL           string   `json:"url"`
	Title         string   `json:"title"`
	ContentHTML   string   `json:"content_html"`
	Summary       string   `json:"summary,omitempty"`
	DatePublished string   `json:"date_published"`
	DateModified  string   `json:"date_modified,omitempty"`
	Tags          []string `json:"tags,omitempty"`
}

// BuildJSONFeed generates a JSON Feed 1.1 document for published posts.
func BuildJSONFeed(meta SiteMeta, posts []store.Post) ([]byte, error) {
	base := meta.baseURL()
	items := make([]jsonFeedItem, 0, len(posts))
	for _, p := range posts {
		pubTime := p.CreatedAt
		if p.PublishedAt != nil {
			pubTime = *p.PublishedAt
		}
		link := base + "/" + p.Slug
		tags := make([]string, 0, len(p.Tags))
		for _, tg := range p.Tags {
			tags = append(tags, tg.Name)
		}
		items = append(items, jsonFeedItem{
			ID:            link,
			URL:           link,
			Title:         p.Title,
			ContentHTML:   p.BodyHTML,
			Summary:       p.Excerpt,
			DatePublished: pubTime.UTC().Format(time.RFC3339),
			DateModified:  p.UpdatedAt.UTC().Format(time.RFC3339),
			Tags:          tags,
		})
	}

	doc := jsonFeedDoc{
		Version:     "https://jsonfeed.org/version/1.1",
		Title:       meta.Title,
		HomePageURL: base + "/",
		FeedURL:     base + "/feed.json",
		Description: meta.Description,
		Language:    meta.Locale,
		Items:       items,
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal json feed: %w", err)
	}
	return out, nil
}

// --- Sitemap XML ---

type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	Xmlns   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

// BuildSitemap generates a standard sitemap.xml for the home page, published posts,
// published static pages, and active tag pages.
func BuildSitemap(meta SiteMeta, posts []store.Post, pages []store.Post, tags []store.Tag) ([]byte, error) {
	base := meta.baseURL()
	urls := make([]sitemapURL, 0, 1+len(posts)+len(pages)+len(tags))
	urls = append(urls, sitemapURL{Loc: base + "/"})

	for _, p := range posts {
		urls = append(urls, sitemapURL{
			Loc:     base + "/" + p.Slug,
			LastMod: p.UpdatedAt.UTC().Format("2006-01-02"),
		})
	}
	for _, pg := range pages {
		urls = append(urls, sitemapURL{
			Loc:     base + "/" + pg.Slug,
			LastMod: pg.UpdatedAt.UTC().Format("2006-01-02"),
		})
	}
	for _, tg := range tags {
		urls = append(urls, sitemapURL{
			Loc: base + "/tag/" + tg.Slug,
		})
	}

	doc := sitemapURLSet{
		Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9",
		URLs:  urls,
	}
	body, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal sitemap: %w", err)
	}
	return append([]byte(xml.Header), body...), nil
}

// BuildRobots generates robots.txt pointing to sitemap.xml.
func BuildRobots(meta SiteMeta) []byte {
	base := meta.baseURL()
	var b strings.Builder
	b.WriteString("User-agent: *\n")
	b.WriteString("Allow: /\n")
	b.WriteString("Disallow: /admin\n")
	b.WriteString("Disallow: /setup\n")
	if base != "" {
		fmt.Fprintf(&b, "\nSitemap: %s/sitemap.xml\n", base)
	}
	return []byte(b.String())
}

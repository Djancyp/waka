package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

// WebScraper scrapes and extracts content from web pages
type WebScraper struct {
	client      *http.Client
	maxPages    int
	maxDepth    int
	userAgent   string
}

// ScrapedPage represents a scraped web page
type ScrapedPage struct {
	URL         string
	Title       string
	Content     string
	Links       []string
	ScrapedAt   time.Time
	Metadata    PageMetadata
}

// PageMetadata holds page metadata
type PageMetadata struct {
	Description string
	Author      string
	Keywords    []string
}

// NewWebScraper creates a new web scraper
func NewWebScraper(maxPages, maxDepth int) *WebScraper {
	if maxPages <= 0 {
		maxPages = 100
	}
	if maxDepth <= 0 {
		maxDepth = 2
	}

	return &WebScraper{
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
		maxPages:  maxPages,
		maxDepth:  maxDepth,
		userAgent: "Mozilla/5.0 (compatible; WakaBot/1.0; +https://github.com/yourorg/waka)",
	}
}

// Scrape scrapes a single URL
func (s *WebScraper) Scrape(ctx context.Context, rawURL string) (*ScrapedPage, error) {
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}

	// Create request
	req, err := http.NewRequestWithContext(ctx, "GET", parsedURL.String(), nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", s.userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")

	// Fetch page
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch URL: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, resp.Status)
	}

	// Parse HTML
	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to parse HTML: %w", err)
	}

	// Extract content
	page := &ScrapedPage{
		URL:       parsedURL.String(),
		Title:     doc.Find("title").First().Text(),
		ScrapedAt: time.Now(),
		Links:     make([]string, 0),
	}

	// Extract metadata
	page.Metadata.Description, _ = doc.Find("meta[name=description]").Attr("content")
	page.Metadata.Author, _ = doc.Find("meta[name=author]").Attr("content")
	
	keywords, exists := doc.Find("meta[name=keywords]").Attr("content")
	if exists {
		page.Metadata.Keywords = strings.Split(keywords, ",")
	}

	// Extract main content
	page.Content = s.extractContent(doc)

	// Extract links
	doc.Find("a[href]").Each(func(i int, s *goquery.Selection) {
		href, exists := s.Attr("href")
		if exists {
			// Convert to absolute URL
			absURL, err := parsedURL.Parse(href)
			if err == nil && absURL.Host == parsedURL.Host {
				page.Links = append(page.Links, absURL.String())
			}
		}
	})

	return page, nil
}

// ScrapeMultiple scrapes multiple URLs
func (s *WebScraper) ScrapeMultiple(ctx context.Context, urls []string) ([]*ScrapedPage, error) {
	pages := make([]*ScrapedPage, 0, len(urls))

	for i, rawURL := range urls {
		select {
		case <-ctx.Done():
			return pages, ctx.Err()
		default:
		}

		fmt.Printf("Web: Scraping %d/%d: %s\n", i+1, len(urls), rawURL)
		
		page, err := s.Scrape(ctx, rawURL)
		if err != nil {
			fmt.Printf("Web: Failed to scrape %s: %v\n", rawURL, err)
			continue
		}

		pages = append(pages, page)
	}

	return pages, nil
}

// ScrapeWithDepth scrapes a URL and follows links up to maxDepth
func (s *WebScraper) ScrapeWithDepth(ctx context.Context, startURL string) ([]*ScrapedPage, error) {
	visited := make(map[string]bool)
	pages := make([]*ScrapedPage, 0)
	toVisit := []string{startURL}
	depth := 0

	for len(toVisit) > 0 && len(pages) < s.maxPages && depth < s.maxDepth {
		select {
		case <-ctx.Done():
			return pages, ctx.Err()
		default:
		}

		currentURL := toVisit[0]
		toVisit = toVisit[1:]

		if visited[currentURL] {
			continue
		}
		visited[currentURL] = true

		fmt.Printf("Web: Scraping (depth %d): %s\n", depth, currentURL)

		page, err := s.Scrape(ctx, currentURL)
		if err != nil {
			fmt.Printf("Web: Failed: %v\n", err)
			continue
		}

		pages = append(pages, page)

		// Add links to visit
		for _, link := range page.Links {
			if !visited[link] && len(pages) < s.maxPages {
				toVisit = append(toVisit, link)
			}
		}

		// Track depth
		if len(toVisit) == 0 {
			depth++
		}
	}

	return pages, nil
}

// extractContent extracts main text content from HTML
func (s *WebScraper) extractContent(doc *goquery.Document) string {
	var content strings.Builder

	// Remove script and style elements
	doc.Find("script, style, noscript, nav, footer, header").Remove()

	// Extract text from main content areas
	areas := []string{"article", "main", "div.content", "div.main", "body"}
	
	for _, selector := range areas {
		selected := doc.Find(selector)
		if selected.Length() > 0 {
			s.extractText(selected, &content)
			break
		}
	}

	// If no main content found, extract from body
	if content.Len() == 0 {
		s.extractText(doc.Find("body"), &content)
	}

	return strings.TrimSpace(content.String())
}

// extractText extracts text from a selection
func (s *WebScraper) extractText(sel *goquery.Selection, content *strings.Builder) {
	sel.Contents().Each(func(i int, s *goquery.Selection) {
		text := strings.TrimSpace(s.Text())
		
		if s.Is("p") || s.Is("h1") || s.Is("h2") || s.Is("h3") || 
		          s.Is("h4") || s.Is("h5") || s.Is("h6") {
			if text != "" {
				content.WriteString("\n\n")
				content.WriteString(text)
			}
		} else if s.Is("li") {
			if text != "" {
				content.WriteString("\n• ")
				content.WriteString(text)
			}
		} else if s.Is("br") {
			content.WriteString("\n")
		} else if text != "" {
			content.WriteString(text)
			content.WriteString(" ")
		}
	})
}

// ChunkPages chunks scraped pages for indexing
func (s *WebScraper) ChunkPages(pages []*ScrapedPage, maxChunkSize int) []*Document {
	if maxChunkSize <= 0 {
		maxChunkSize = 2000
	}

	documents := make([]*Document, 0)
	chunkIndex := 0

	for _, page := range pages {
		// Create a chunk for the entire page
		if len(page.Content) <= maxChunkSize {
			doc := s.createPageChunk(page, chunkIndex)
			documents = append(documents, doc)
			chunkIndex++
		} else {
			// Split large pages into multiple chunks
			chunks := s.splitContent(page.Content, maxChunkSize)
			for _, chunk := range chunks {
				doc := s.createPageChunk(page, chunkIndex)
				doc.Content = chunk
				documents = append(documents, doc)
				chunkIndex++
			}
		}
	}

	return documents
}

// splitContent splits content into chunks
func (s *WebScraper) splitContent(content string, maxSize int) []string {
	chunks := make([]string, 0)
	
	// Split by paragraphs
	paragraphs := strings.Split(content, "\n\n")
	currentChunk := ""

	for _, para := range paragraphs {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}

		if len(currentChunk)+len(para) <= maxSize {
			if currentChunk == "" {
				currentChunk = para
			} else {
				currentChunk += "\n\n" + para
			}
		} else {
			if currentChunk != "" {
				chunks = append(chunks, currentChunk)
			}
			currentChunk = para
		}
	}

	if currentChunk != "" {
		chunks = append(chunks, currentChunk)
	}

	return chunks
}

// createPageChunk creates a document chunk from a page
func (s *WebScraper) createPageChunk(page *ScrapedPage, chunkIndex int) *Document {
	var content strings.Builder

	content.WriteString(fmt.Sprintf("Web Page: %s\n", page.Title))
	content.WriteString(fmt.Sprintf("URL: %s\n\n", page.URL))
	
	if page.Metadata.Description != "" {
		content.WriteString(fmt.Sprintf("Description: %s\n\n", page.Metadata.Description))
	}

	content.WriteString(page.Content)

	// Generate ID
	hash := sha256.Sum256([]byte(fmt.Sprintf("web:%s:%d", page.URL, chunkIndex)))
	id := hex.EncodeToString(hash[:8])

	return &Document{
		ID:      id,
		Content: content.String(),
		Metadata: DocumentMetadata{
			FilePath:   fmt.Sprintf("web:%s", page.URL),
			IndexedAt:  time.Now(),
			ChunkIndex: chunkIndex,
		},
	}
}

// Document represents a document for indexing
type Document struct {
	ID       string
	Content  string
	Metadata DocumentMetadata
}

// DocumentMetadata holds document metadata
type DocumentMetadata struct {
	FilePath   string
	IndexedAt  time.Time
	ChunkIndex int
}

// ReadFromURL fetches and extracts text from a URL
func ReadFromURL(ctx context.Context, rawURL string) (string, error) {
	scraper := NewWebScraper(1, 0)
	page, err := scraper.Scrape(ctx, rawURL)
	if err != nil {
		return "", err
	}
	return page.Content, nil
}

// ValidateURL validates a URL
func ValidateURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return err
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("only HTTP and HTTPS URLs are supported")
	}

	if parsed.Host == "" {
		return fmt.Errorf("invalid URL: missing host")
	}

	return nil
}

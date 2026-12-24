package chunker

import (
	"fmt"
	"strings"
	"unicode"
)

const (
	DefaultChunkSize	= 1200 //1200 runes to add
	DefaultChunkOverlap = 200 // 200 runes for default overlap
)

type Config struct {
	ChunkSize		int
	ChunkOverlap	int
}

type PageText struct {
	Page	int
	Text	string
}

type Chunk struct {
	Index		int
	Page		int
	Content		string
}

type Chunker struct {
	chunkSize		int
	chunkOverlap	int
}

func NewChunker(cfg Config) (*Chunker, error) {
	if cfg.ChunkSize == 0 {
		cfg.ChunkSize = DefaultChunkSize
	}
	if cfg.ChunkOverlap == 0 {
		cfg.ChunkOverlap = DefaultChunkOverlap
	}

	if cfg.ChunkSize <= 0 {
		return nil, fmt.Errorf("chunk size cannot be negative")
	}
	if cfg.ChunkOverlap < 0 {
		return nil, fmt.Errorf("chunk overlap cannot be negative")
	}
	if cfg.ChunkOverlap >= cfg.ChunkSize {
		return nil, fmt.Errorf("chunk overlap must be smaller than chunk size")
	}

	return &Chunker{
		chunkSize: cfg.ChunkSize,
		chunkOverlap: cfg.ChunkOverlap,
	}, nil
}


// Chunk splits page text independently, preserving its original page number.
// Chunk indices are zero-based and increase across all pages.
func (c *Chunker) Chunk(pages []PageText) ([]Chunk, error) {
	var chunks []Chunk

	for _, page := range pages {
		if page.Page < 1 {
			return nil, fmt.Errorf("invalid page number %d: page numbers are 1-based", page.Page)
		}

		text := strings.TrimSpace(page.Text)
		if text == "" {
			continue
		}

		pageChunks := c.chunkPage(page.Page, text)
		for _, chunk := range pageChunks {
			chunk.Index = len(chunks)
			chunks = append(chunks, chunk)
		}
	}

	return chunks, nil
}

func (c *Chunker) chunkPage(page int, text string) []Chunk {
	runes := []rune(text)
	var chunks []Chunk

	for start := 0; start < len(runes); {
		end := start + c.chunkSize
		if end >= len(runes) {
			end = len(runes)
		} else {
			end = c.findSplitPoint(runes, start, end)
		}

		content := strings.TrimSpace(string(runes[start:end]))
		if content != "" {
			chunks = append(chunks, Chunk{
				Page: page,
				Content: content,	
			})
		}

		if end == len(runes) {
			break
		}

		nextStart := end - c.chunkOverlap
		if nextStart <= start {
			// Just a defensive guard
			nextStart = end
		}

		start = nextStart
	}
	return chunks
}

// findSplitPoint prefers a whitespace boundary near the end of the chunk
func (c *Chunker) findSplitPoint(runes []rune, start, end int) int {
	minimum := start + (c.chunkSize * 4 / 5)

	for i := end - 1; i > minimum; i-- {
		if unicode.IsSpace(runes[i]) {
			return i + 1
		}
	}

	return end
}


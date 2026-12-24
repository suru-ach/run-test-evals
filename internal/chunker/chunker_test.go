package chunker

import (
	"reflect"
	"strings"
	"testing"
)

func TestNewChunkerDefaults(t *testing.T) {
	c, err := NewChunker(Config{})
	if err != nil {
		t.Fatalf("NewChunker() error = %v", err)
	}
	if c.chunkSize != DefaultChunkSize {
		t.Errorf("chunkSize = %d, want %d", c.chunkSize, DefaultChunkSize)
	}
	if c.chunkOverlap != DefaultChunkOverlap {
		t.Errorf("chunkOverlap = %d, want %d", c.chunkOverlap, DefaultChunkOverlap)
	}
}

func TestNewChunkerCustomConfig(t *testing.T) {
	c, err := NewChunker(Config{ChunkSize: 100, ChunkOverlap: 20})
	if err != nil {
		t.Fatalf("NewChunker() error = %v", err)
	}
	if c.chunkSize != 100 {
		t.Errorf("chunkSize = %d, want 100", c.chunkSize)
	}
	if c.chunkOverlap != 20 {
		t.Errorf("chunkOverlap = %d, want 20", c.chunkOverlap)
	}
}

func TestNewChunkerInvalidConfig(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
		want string
	}{
		{
			name: "negative chunk size",
			cfg:  Config{ChunkSize: -1, ChunkOverlap: 1},
			want: "chunk size cannot be negative",
		},
		{
			name: "negative chunk overlap",
			cfg:  Config{ChunkSize: 100, ChunkOverlap: -1},
			want: "chunk overlap cannot be negative",
		},
		{
			name: "overlap equal to chunk size",
			cfg:  Config{ChunkSize: 100, ChunkOverlap: 100},
			want: "chunk overlap must be smaller than chunk size",
		},
		{
			name: "overlap larger than chunk size",
			cfg:  Config{ChunkSize: 100, ChunkOverlap: 150},
			want: "chunk overlap must be smaller than chunk size",
		},
		{
			name: "zero overlap falls back to default above small chunk size",
			cfg:  Config{ChunkSize: 100},
			want: "chunk overlap must be smaller than chunk size",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewChunker(tt.cfg)
			if err == nil {
				t.Fatal("expected an error, got nil")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %q, want substring %q", err, tt.want)
			}
		})
	}
}

func TestChunkInvalidPageNumber(t *testing.T) {
	tests := []struct {
		name  string
		pages []PageText
		want  string
	}{
		{
			name:  "zero page",
			pages: []PageText{{Page: 0, Text: "hello"}},
			want:  "invalid page number 0: page numbers are 1-based",
		},
		{
			name:  "negative page",
			pages: []PageText{{Page: -2, Text: "hello"}},
			want:  "invalid page number -2: page numbers are 1-based",
		},
		{
			name: "invalid page after valid page discards all chunks",
			pages: []PageText{
				{Page: 1, Text: "ok"},
				{Page: 0, Text: "bad"},
			},
			want: "invalid page number 0: page numbers are 1-based",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := NewChunker(Config{})
			if err != nil {
				t.Fatalf("NewChunker() error = %v", err)
			}

			chunks, err := c.Chunk(tt.pages)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want substring %q", err, tt.want)
			}
			if chunks != nil {
				t.Errorf("chunks = %#v, want nil", chunks)
			}
		})
	}
}

func TestChunkSkipsEmptyPages(t *testing.T) {
	c, err := NewChunker(Config{})
	if err != nil {
		t.Fatalf("NewChunker() error = %v", err)
	}

	chunks, err := c.Chunk([]PageText{
		{Page: 1, Text: "   "},
		{Page: 2, Text: "\n\t "},
	})
	if err != nil {
		t.Fatalf("Chunk() error = %v", err)
	}
	if len(chunks) != 0 {
		t.Errorf("got %d chunks, want 0: %#v", len(chunks), chunks)
	}
}

func TestChunkSinglePage(t *testing.T) {
	c, err := NewChunker(Config{})
	if err != nil {
		t.Fatalf("NewChunker() error = %v", err)
	}

	chunks, err := c.Chunk([]PageText{{Page: 1, Text: "  \n hello world \t "}})
	if err != nil {
		t.Fatalf("Chunk() error = %v", err)
	}

	want := []Chunk{{Index: 0, Page: 1, Content: "hello world"}}
	if !reflect.DeepEqual(chunks, want) {
		t.Errorf("chunks = %#v, want %#v", chunks, want)
	}
}

func TestChunkMultiplePagesAndIndices(t *testing.T) {
	c, err := NewChunker(Config{ChunkSize: 4, ChunkOverlap: 1})
	if err != nil {
		t.Fatalf("NewChunker() error = %v", err)
	}

	chunks, err := c.Chunk([]PageText{
		{Page: 2, Text: "  abcdefgh  "},
		{Page: 1, Text: "  "},
		{Page: 5, Text: "ijkl"},
	})
	if err != nil {
		t.Fatalf("Chunk() error = %v", err)
	}

	want := []Chunk{
		{Index: 0, Page: 2, Content: "abcd"},
		{Index: 1, Page: 2, Content: "defg"},
		{Index: 2, Page: 2, Content: "gh"},
		{Index: 3, Page: 5, Content: "ijkl"},
	}
	if !reflect.DeepEqual(chunks, want) {
		t.Errorf("chunks = %#v, want %#v", chunks, want)
	}
}

func TestChunkSplitsHardBoundary(t *testing.T) {
	c, err := NewChunker(Config{ChunkSize: 4, ChunkOverlap: 1})
	if err != nil {
		t.Fatalf("NewChunker() error = %v", err)
	}

	chunks, err := c.Chunk([]PageText{{Page: 1, Text: "abcdefghij"}})
	if err != nil {
		t.Fatalf("Chunk() error = %v", err)
	}

	want := []Chunk{
		{Index: 0, Page: 1, Content: "abcd"},
		{Index: 1, Page: 1, Content: "defg"},
		{Index: 2, Page: 1, Content: "ghij"},
	}
	if !reflect.DeepEqual(chunks, want) {
		t.Errorf("chunks = %#v, want %#v", chunks, want)
	}
}

func TestChunkSplitsOnUnicodeRunes(t *testing.T) {
	c, err := NewChunker(Config{ChunkSize: 3, ChunkOverlap: 1})
	if err != nil {
		t.Fatalf("NewChunker() error = %v", err)
	}

	chunks, err := c.Chunk([]PageText{{Page: 1, Text: "åéîöü"}})
	if err != nil {
		t.Fatalf("Chunk() error = %v", err)
	}

	want := []Chunk{
		{Index: 0, Page: 1, Content: "åéî"},
		{Index: 1, Page: 1, Content: "îöü"},
	}
	if !reflect.DeepEqual(chunks, want) {
		t.Errorf("chunks = %#v, want %#v", chunks, want)
	}
}

func TestChunkPrefersWhitespaceBoundary(t *testing.T) {
	c, err := NewChunker(Config{ChunkSize: 20, ChunkOverlap: 1})
	if err != nil {
		t.Fatalf("NewChunker() error = %v", err)
	}

	a := strings.Repeat("a", 17)
	b := strings.Repeat("b", 10)
	chunks, err := c.Chunk([]PageText{{Page: 1, Text: a + " " + b}})
	if err != nil {
		t.Fatalf("Chunk() error = %v", err)
	}

	want := []Chunk{
		{Index: 0, Page: 1, Content: a},
		{Index: 1, Page: 1, Content: b},
	}
	if !reflect.DeepEqual(chunks, want) {
		t.Errorf("chunks = %#v, want %#v", chunks, want)
	}
}

func TestFindSplitPoint(t *testing.T) {
	c := &Chunker{chunkSize: 100}

	tests := []struct {
		name  string
		text  string
		start int
		end   int
		want  int
	}{
		{
			name:  "splits at whitespace near the end",
			text:  strings.Repeat("a", 90) + " " + strings.Repeat("b", 20),
			start: 0,
			end:   100,
			want:  91,
		},
		{
			name:  "splits after newline",
			text:  strings.Repeat("a", 90) + "\n" + strings.Repeat("b", 20),
			start: 0,
			end:   100,
			want:  91,
		},
		{
			name:  "ignores whitespace at minimum boundary",
			text:  strings.Repeat("a", 80) + " " + strings.Repeat("b", 30),
			start: 0,
			end:   100,
			want:  100,
		},
		{
			name:  "ignores whitespace before minimum boundary",
			text:  strings.Repeat("a", 50) + " " + strings.Repeat("b", 60),
			start: 0,
			end:   100,
			want:  100,
		},
		{
			name:  "no whitespace falls back to end",
			text:  strings.Repeat("a", 120),
			start: 0,
			end:   100,
			want:  100,
		},
		{
			name:  "respects start offset",
			text:  strings.Repeat("a", 135) + " " + strings.Repeat("b", 30),
			start: 50,
			end:   150,
			want:  136,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runes := []rune(tt.text)
			if got := c.findSplitPoint(runes, tt.start, tt.end); got != tt.want {
				t.Errorf("findSplitPoint() = %d, want %d", got, tt.want)
			}
		})
	}
}

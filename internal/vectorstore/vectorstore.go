package vectorstore

import "context"

type VectorStore interface {
	Search(ctx context.Context, request SearchRequest) ([]SearchResult, error)
	Upsert(ctx context.Context, points []Point) error
	DeleteByDocument(ctx context.Context, documentID string) error
	EnsureCollection(ctx context.Context) error
}

type Point struct {
	ID      string
	Vector  []float32
	Payload ChunkPayload
}

type ChunkPayload struct {
	DocumentID string `json:"document_id"`
	ChunkID    string `json:"chunk_id"`
	Filename   string `json:"filename"`
	Page       int    `json:"page"`
	Content    string `json:"content"`
}

type SearchRequest struct {
	Vector      []float32
	DocumentIDs []string
	TopK        int
}

type SearchResult struct {
	Point Point
	Score float32
}


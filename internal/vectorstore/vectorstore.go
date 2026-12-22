package vectorstore

type VectorStore interface {
	Search()
	Upsert()
	Delete()
	EnsureCollection()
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


package vectorstore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"uuid"
)

const (
	defaultQdrantURL      = "http://qdrant:6333"
	defaultCollection     = "document_chunks"
	defaultVectorSize     = 768
	qdrantStoreTimeout    = 30 * time.Second
	maxQdrantResponseSize = 16 << 20
)

type QdrantConfig struct {
	BaseURL    string
	Collection string
	VectorSize int
	HTTPClient *http.Client
}

type QdrantStore struct {
	baseURL    string
	collection string
	vectorSize int
	client     *http.Client
}

func NewQrantStore(cfg QdrantConfig) (*QdrantStore, error) {

	baseURL := strings.TrimRight(cfg.BaseURL, "/")
	if baseURL == "" {
		baseURL = defaultQdrantURL
	}

	parsedURL, err := url.Parse(baseURL)
	if err != nil || parsedURL.Scheme == "" || parsedURL.Host == "" {
		return nil, fmt.Errorf("invalid Qdrant base URL %q", baseURL)
	}

	collection := cfg.Collection
	if collection == "" {
		collection = defaultCollection
	}

	vectorSize := cfg.VectorSize
	if vectorSize == 0 {
		vectorSize = defaultVectorSize
	}
	if vectorSize < 1 {
		return nil, fmt.Errorf("vector size must be positive")
	}

	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: qdrantStoreTimeout}
	}

	return &QdrantStore{
		baseURL:    baseURL,
		collection: collection,
		vectorSize: vectorSize,
		client:     client,
	}, nil
}

func (s *QdrantStore) collectionURL() string {
	return s.baseURL + "/collections/" + url.PathEscape(s.collection)
}

// EnsureCollection create the collection if it does not exist.
// If it already exists, its vector configuration must match this state.
func (s *QdrantStore) EnsureCollection(ctx context.Context) error {
	resp, err := s.do(ctx, http.MethodGet, s.collectionURL(), nil)
	if err != nil {
		return fmt.Errorf("get Qdrant collection: %w", err)
	}

	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return s.createCollection(ctx)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return responseError(resp)
	}

	var result struct {
		Result struct {
			Config struct {
				Params struct {
					Vectors struct {
						Size     int    `json:"size"`
						Distance string `json:"distance"`
					} `json:"vectors"`
				} `json:"params"`
			} `json:"config"`
		} `json:"result"`
	}

	if err := json.NewDecoder(io.LimitReader(resp.Body, maxQdrantResponseSize)).Decode(&result); err != nil {
		return fmt.Errorf("decode Qdrant collection info: %w", err)
	}

	vectors := result.Result.Config.Params.Vectors
	if vectors.Size != s.vectorSize {
		return fmt.Errorf(
			"Qdrant collection %q has vector size %d; configured size is %d",
			s.collection, vectors.Size, s.vectorSize,
		)
	}
	if !strings.EqualFold(vectors.Distance, "Cosine") {
		return fmt.Errorf(
			"Qdrant collection %q uses %q distance; expected Cosine",
			s.collection, vectors.Distance,
		)
	}

	return nil
}

func (s *QdrantStore) createCollection(ctx context.Context) error {
	body := struct {
		Vectors struct {
			Size     int    `json:"size"`
			Distance string `json:"distance"`
		} `json:"vectors"`
	}{}
	body.Vectors.Size = s.vectorSize
	body.Vectors.Distance = "Cosine"

	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal collection config: %w", err)
	}

	resp, err := s.do(ctx, http.MethodPut, s.collectionURL(), data)
	if err != nil {
		return fmt.Errorf("create Qdrant collection: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return responseError(resp)
	}
	return nil
}

func (s *QdrantStore) Upsert(ctx context.Context, points []Point) error {
	if len(points) == 0 {
		return nil
	}

	type qdrantPoint struct {
		ID      string       `json:"id"`
		Vector  []float32    `json:"vector"`
		Payload ChunkPayload `json:"payload"`
	}

	request := struct {
		Points []qdrantPoint `json:"points"`
	}{
		Points: make([]qdrantPoint, 0, len(points)),
	}

	for i, point := range points {
		id, err := uuid.Parse(point.ID)
		if err != nil {
			return fmt.Errorf("point %d has invalid UUID %q: %w", i, point.ID, err)
		}
		if len(point.Vector) != s.vectorSize {
			return fmt.Errorf(
				"point %s has vector size %d; expected %d",
				point.ID, len(point.Vector), s.vectorSize,
			)
		}

		request.Points = append(request.Points, qdrantPoint{
			ID:      id.String(),
			Vector:  point.Vector,
			Payload: point.Payload,
		})
	}

	data, err := json.Marshal(request)
	if err != nil {
		return fmt.Errorf("marshal Qdrant points: %w", err)
	}

	endpoint := s.collectionURL() + "/points?wait=true"
	resp, err := s.do(ctx, http.MethodPut, endpoint, data)
	if err != nil {
		return fmt.Errorf("upsert Qdrant points: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return responseError(resp)
	}
	return nil
}

func (s *QdrantStore) Search(ctx context.Context, request SearchRequest) ([]SearchResult, error) {
	if len(request.Vector) != s.vectorSize {
		return nil, fmt.Errorf(
			"query vector size is %d; expected %d",
			len(request.Vector), s.vectorSize,
		)
	}
	if request.TopK < 1 {
		return nil, fmt.Errorf("top_k must be positive")
	}

	type matchAny struct {
		Any []string `json:"any"`
	}
	type filterCondition struct {
		Key   string   `json:"key"`
		Match matchAny `json:"match"`
	}

	body := struct {
		Vector []float32 `json:"vector"`
		Filter *struct {
			Must []filterCondition `json:"must"`
		} `json:"filter,omitempty"`
		Limit       int  `json:"limit"`
		WithPayload bool `json:"with_payload"`
	}{
		Vector:      request.Vector,
		Limit:       request.TopK,
		WithPayload: true,
	}

	if len(request.DocumentIDs) > 0 {
		ids := make([]string, 0, len(request.DocumentIDs))
		for _, rawID := range request.DocumentIDs {
			id, err := uuid.Parse(rawID)
			if err != nil {
				return nil, fmt.Errorf("invalid document UUID %q: %w", rawID, err)
			}
			ids = append(ids, id.String())
		}

		body.Filter = &struct {
			Must []filterCondition `json:"must"`
		}{
			Must: []filterCondition{
				{
					Key: "document_id",
					Match: matchAny{
						Any: ids,
					},
				},
			},
		}
	}

	data, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal Qdrant search request: %w", err)
	}

	endpoint := s.collectionURL() + "/points/search"
	resp, err := s.do(ctx, http.MethodPost, endpoint, data)
	if err != nil {
		return nil, fmt.Errorf("search Qdrant points: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, responseError(resp)
	}

	var result struct {
		Result []struct {
			ID      string       `json:"id"`
			Score   float32      `json:"score"`
			Payload ChunkPayload `json:"payload"`
		} `json:"result"`
	}

	if err := json.NewDecoder(io.LimitReader(resp.Body, maxQdrantResponseSize)).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode Qdrant search response: %w", err)
	}

	searchResults := make([]SearchResult, 0, len(result.Result))
	for _, item := range result.Result {
		searchResults = append(searchResults, SearchResult{
			Point: Point{
				ID:      item.ID,
				Payload: item.Payload,
			},
			Score: item.Score,
		})
	}

	return searchResults, nil
}

func (s *QdrantStore) DeleteByDocument(ctx context.Context, documentID string) error {
	id, err := uuid.Parse(documentID)
	if err != nil {
		return fmt.Errorf("invalid document UUID %q: %w", documentID, err)
	}

	body := struct {
		Filter struct {
			Must []struct {
				Key   string `json:"key"`
				Match struct {
					Value string `json:"value"`
				} `json:"match"`
			} `json:"must"`
		} `json:"filter"`
	}{}

	condition := struct {
		Key   string `json:"key"`
		Match struct {
			Value string `json:"value"`
		} `json:"match"`
	}{
		Key: "document_id",
	}
	condition.Match.Value = id.String()
	body.Filter.Must = append(body.Filter.Must, condition)

	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal Qdrant delete request: %w", err)
	}

	endpoint := s.collectionURL() + "/points/delete?wait=true"
	resp, err := s.do(ctx, http.MethodPost, endpoint, data)
	if err != nil {
		return fmt.Errorf("delete Qdrant document points: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return responseError(resp)
	}
	return nil
}

func (s *QdrantStore) do(
	ctx context.Context,
	method string,
	endpoint string,
	body []byte,
) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	return s.client.Do(req)
}

func responseError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return fmt.Errorf("Qdrant returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
}

var _ VectorStore = (*QdrantStore)(nil)

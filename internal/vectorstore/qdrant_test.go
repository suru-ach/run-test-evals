package vectorstore

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testDocumentID = "550e8400-e29b-41d4-a716-446655440000"
	testChunkID    = "6ba7b810-9dad-11d1-80b4-00c04fd430c8"
)

type recordedRequest struct {
	method string
	path   string
	query  string
	header http.Header
	body   []byte
}

type fakeQdrant struct {
	mu       sync.Mutex
	requests []recordedRequest
	respond  func(w http.ResponseWriter, r *http.Request, body []byte)
}

func (f *fakeQdrant) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)

	f.mu.Lock()
	f.requests = append(f.requests, recordedRequest{
		method: r.Method,
		path:   r.URL.Path,
		query:  r.URL.RawQuery,
		header: r.Header.Clone(),
		body:   body,
	})
	f.mu.Unlock()

	f.respond(w, r, body)
}

func (f *fakeQdrant) snapshot() []recordedRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]recordedRequest(nil), f.requests...)
}

func respondJSON(status int, payload string) func(http.ResponseWriter, *http.Request, []byte) {
	return func(w http.ResponseWriter, _ *http.Request, _ []byte) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, payload)
	}
}

func newTestStore(t *testing.T, fake *fakeQdrant) *QdrantStore {
	t.Helper()

	if fake.respond == nil {
		fake.respond = respondJSON(http.StatusOK, `{}`)
	}

	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)

	store, err := NewQrantStore(QdrantConfig{
		BaseURL:    srv.URL,
		Collection: "test_chunks",
		VectorSize: 4,
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatalf("NewQrantStore() error = %v", err)
	}
	return store
}

func decodeJSON(t *testing.T, data []byte) map[string]any {
	t.Helper()

	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("decode JSON %q: %v", string(data), err)
	}
	return out
}

func asMap(t *testing.T, v any) map[string]any {
	t.Helper()

	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("value %#v is not a JSON object", v)
	}
	return m
}

func asSlice(t *testing.T, v any) []any {
	t.Helper()

	s, ok := v.([]any)
	if !ok {
		t.Fatalf("value %#v is not a JSON array", v)
	}
	return s
}

func TestNewQdrantStoreDefaults(t *testing.T) {
	store, err := NewQrantStore(QdrantConfig{})
	if err != nil {
		t.Fatalf("NewQrantStore() error = %v", err)
	}

	if store.baseURL != defaultQdrantURL {
		t.Errorf("baseURL = %q, want %q", store.baseURL, defaultQdrantURL)
	}
	if store.collection != defaultCollection {
		t.Errorf("collection = %q, want %q", store.collection, defaultCollection)
	}
	if store.vectorSize != defaultVectorSize {
		t.Errorf("vectorSize = %d, want %d", store.vectorSize, defaultVectorSize)
	}
	if store.client == nil {
		t.Fatal("client is nil, want a default client")
	}
	if store.client.Timeout != qdrantStoreTimeout {
		t.Errorf("client timeout = %v, want %v", store.client.Timeout, qdrantStoreTimeout)
	}
}

func TestNewQdrantStoreTrimsTrailingSlash(t *testing.T) {
	store, err := NewQrantStore(QdrantConfig{BaseURL: "http://example.com/"})
	if err != nil {
		t.Fatalf("NewQrantStore() error = %v", err)
	}
	if store.baseURL != "http://example.com" {
		t.Errorf("baseURL = %q, want %q", store.baseURL, "http://example.com")
	}
}

func TestNewQdrantStoreCustomConfig(t *testing.T) {
	client := &http.Client{Timeout: time.Second}

	store, err := NewQrantStore(QdrantConfig{
		BaseURL:    "http://example.com",
		Collection: "custom",
		VectorSize: 1536,
		HTTPClient: client,
	})
	if err != nil {
		t.Fatalf("NewQrantStore() error = %v", err)
	}

	if store.baseURL != "http://example.com" {
		t.Errorf("baseURL = %q", store.baseURL)
	}
	if store.collection != "custom" {
		t.Errorf("collection = %q", store.collection)
	}
	if store.vectorSize != 1536 {
		t.Errorf("vectorSize = %d", store.vectorSize)
	}
	if store.client != client {
		t.Error("client was not the provided client")
	}
}

func TestNewQdrantStoreInvalidConfig(t *testing.T) {
	tests := []struct {
		name string
		cfg  QdrantConfig
		want string
	}{
		{
			name: "invalid URL",
			cfg:  QdrantConfig{BaseURL: "://not-a-url"},
			want: "invalid Qdrant base URL",
		},
		{
			name: "missing scheme",
			cfg:  QdrantConfig{BaseURL: "example.com:6333"},
			want: "invalid Qdrant base URL",
		},
		{
			name: "negative vector size",
			cfg:  QdrantConfig{VectorSize: -1},
			want: "vector size must be positive",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewQrantStore(tt.cfg)
			if err == nil {
				t.Fatal("expected an error, got nil")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %q, want substring %q", err, tt.want)
			}
		})
	}
}

func TestCollectionURL(t *testing.T) {
	store := &QdrantStore{
		baseURL:    "http://example.com",
		collection: "a/b c",
	}
	if got, want := store.collectionURL(), "http://example.com/collections/a%2Fb%20c"; got != want {
		t.Errorf("collectionURL() = %q, want %q", got, want)
	}
}

func TestEnsureCollectionExisting(t *testing.T) {
	tests := []struct {
		name     string
		size     int
		distance string
		wantErr  string
	}{
		{name: "matching config", size: 4, distance: "Cosine"},
		{name: "distance is case insensitive", size: 4, distance: "cosine"},
		{name: "size mismatch", size: 8, distance: "Cosine", wantErr: "has vector size 8; configured size is 4"},
		{name: "distance mismatch", size: 4, distance: "Dot", wantErr: `uses "Dot" distance; expected Cosine`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeQdrant{
				respond: respondJSON(http.StatusOK, `{"result":{"config":{"params":{"vectors":{"size":`+
					itoa(tt.size)+`,"distance":"`+tt.distance+`"}}}}}`),
			}
			store := newTestStore(t, fake)

			err := store.EnsureCollection(context.Background())
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want substring %q", err, tt.wantErr)
				}
			} else if err != nil {
				t.Fatalf("EnsureCollection() error = %v", err)
			}

			requests := fake.snapshot()
			if len(requests) != 1 {
				t.Fatalf("got %d requests, want 1", len(requests))
			}
			if requests[0].method != http.MethodGet {
				t.Errorf("method = %s, want GET", requests[0].method)
			}
			if requests[0].path != "/collections/test_chunks" {
				t.Errorf("path = %q", requests[0].path)
			}
			if ct := requests[0].header.Get("Content-Type"); ct != "" {
				t.Errorf("Content-Type = %q, want empty for GET", ct)
			}
		})
	}
}

func TestEnsureCollectionCreatesWhenMissing(t *testing.T) {
	fake := &fakeQdrant{}
	fake.respond = func(w http.ResponseWriter, r *http.Request, _ []byte) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"status":{"error":"not found"}}`)
			return
		}
		respondJSON(http.StatusOK, `{}`)(w, r, nil)
	}
	store := newTestStore(t, fake)

	if err := store.EnsureCollection(context.Background()); err != nil {
		t.Fatalf("EnsureCollection() error = %v", err)
	}

	requests := fake.snapshot()
	if len(requests) != 2 {
		t.Fatalf("got %d requests, want 2", len(requests))
	}
	if requests[0].method != http.MethodGet {
		t.Errorf("first method = %s, want GET", requests[0].method)
	}

	create := requests[1]
	if create.method != http.MethodPut {
		t.Errorf("create method = %s, want PUT", create.method)
	}
	if create.path != "/collections/test_chunks" {
		t.Errorf("create path = %q", create.path)
	}
	if ct := create.header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("create Content-Type = %q, want application/json", ct)
	}

	want := map[string]any{
		"vectors": map[string]any{
			"size":     float64(4),
			"distance": "Cosine",
		},
	}
	if got := decodeJSON(t, create.body); !reflect.DeepEqual(got, want) {
		t.Errorf("create body = %#v, want %#v", got, want)
	}
}

func TestEnsureCollectionErrors(t *testing.T) {
	tests := []struct {
		name    string
		respond func(http.ResponseWriter, *http.Request, []byte)
		want    string
	}{
		{
			name:    "server error on get",
			respond: respondJSON(http.StatusInternalServerError, `{"status":"boom"}`),
			want:    "Qdrant returned HTTP 500",
		},
		{
			name:    "malformed collection info",
			respond: respondJSON(http.StatusOK, `{not json`),
			want:    "decode Qdrant collection info",
		},
		{
			name: "server error on create",
			respond: func(w http.ResponseWriter, r *http.Request, _ []byte) {
				if r.Method == http.MethodGet {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				respondJSON(http.StatusBadRequest, `{"status":"bad"}`)(w, r, nil)
			},
			want: "Qdrant returned HTTP 400",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeQdrant{respond: tt.respond}
			store := newTestStore(t, fake)

			err := store.EnsureCollection(context.Background())
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want substring %q", err, tt.want)
			}
		})
	}
}

func TestEnsureCollectionCanceledContext(t *testing.T) {
	fake := &fakeQdrant{respond: respondJSON(http.StatusOK, `{}`)}
	store := newTestStore(t, fake)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := store.EnsureCollection(ctx); err == nil {
		t.Fatal("expected an error from a canceled context, got nil")
	}
}

func TestUpsertEmpty(t *testing.T) {
	fake := &fakeQdrant{}
	store := newTestStore(t, fake)

	if err := store.Upsert(context.Background(), nil); err != nil {
		t.Fatalf("Upsert() error = %v", err)
	}
	if got := len(fake.snapshot()); got != 0 {
		t.Fatalf("got %d requests, want 0", got)
	}
}

func TestUpsertSuccess(t *testing.T) {
	fake := &fakeQdrant{respond: respondJSON(http.StatusOK, `{"status":"ok"}`)}
	store := newTestStore(t, fake)

	points := []Point{
		{
			ID:     strings.ToUpper(testDocumentID),
			Vector: []float32{1, 2, 3, 4},
			Payload: ChunkPayload{
				DocumentID: testDocumentID,
				ChunkID:    testChunkID,
				Filename:   "doc.txt",
				Page:       2,
				Content:    "hello world",
			},
		},
		{
			ID:     "{" + testChunkID + "}",
			Vector: []float32{4, 3, 2, 1},
		},
	}

	if err := store.Upsert(context.Background(), points); err != nil {
		t.Fatalf("Upsert() error = %v", err)
	}

	requests := fake.snapshot()
	if len(requests) != 1 {
		t.Fatalf("got %d requests, want 1", len(requests))
	}
	req := requests[0]
	if req.method != http.MethodPut {
		t.Errorf("method = %s, want PUT", req.method)
	}
	if req.path != "/collections/test_chunks/points" {
		t.Errorf("path = %q", req.path)
	}
	if req.query != "wait=true" {
		t.Errorf("query = %q, want wait=true", req.query)
	}
	if ct := req.header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	got := decodeJSON(t, req.body)
	gotPoints := asSlice(t, got["points"])
	if len(gotPoints) != 2 {
		t.Fatalf("got %d points, want 2", len(gotPoints))
	}

	first := asMap(t, gotPoints[0])
	if first["id"] != testDocumentID {
		t.Errorf("first id = %v, want %q", first["id"], testDocumentID)
	}
	if !reflect.DeepEqual(first["vector"], []any{float64(1), float64(2), float64(3), float64(4)}) {
		t.Errorf("first vector = %#v", first["vector"])
	}

	wantPayload := map[string]any{
		"document_id": testDocumentID,
		"chunk_id":    testChunkID,
		"filename":    "doc.txt",
		"page":        float64(2),
		"content":     "hello world",
	}
	if payload := asMap(t, first["payload"]); !reflect.DeepEqual(payload, wantPayload) {
		t.Errorf("payload = %#v, want %#v", payload, wantPayload)
	}

	second := asMap(t, gotPoints[1])
	if second["id"] != testChunkID {
		t.Errorf("second id = %v, want %q", second["id"], testChunkID)
	}
	// Payload must be present even when zero-valued.
	if _, ok := second["payload"]; !ok {
		t.Error("second point is missing a payload field")
	}
}

func TestUpsertValidation(t *testing.T) {
	tests := []struct {
		name   string
		points []Point
		want   string
	}{
		{
			name:   "invalid uuid",
			points: []Point{{ID: "not-a-uuid", Vector: []float32{1, 2, 3, 4}}},
			want:   "invalid UUID",
		},
		{
			name:   "wrong vector size",
			points: []Point{{ID: testDocumentID, Vector: []float32{1, 2}}},
			want:   "has vector size 2; expected 4",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeQdrant{}
			store := newTestStore(t, fake)

			err := store.Upsert(context.Background(), tt.points)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want substring %q", err, tt.want)
			}
			if got := len(fake.snapshot()); got != 0 {
				t.Errorf("got %d requests, want 0 (validation should fail before sending)", got)
			}
		})
	}
}

func TestUpsertServerError(t *testing.T) {
	fake := &fakeQdrant{respond: respondJSON(http.StatusBadRequest, `  {"status":"bad"}  `)}
	store := newTestStore(t, fake)

	err := store.Upsert(context.Background(), []Point{
		{ID: testDocumentID, Vector: []float32{1, 2, 3, 4}},
	})
	if err == nil || !strings.Contains(err.Error(), "Qdrant returned HTTP 400") {
		t.Fatalf("error = %v, want Qdrant HTTP 400 error", err)
	}
	if err != nil && !strings.Contains(err.Error(), `{"status":"bad"}`) {
		t.Errorf("error %q should include the trimmed response body", err)
	}
}

func TestSearchSuccess(t *testing.T) {
	fake := &fakeQdrant{
		respond: respondJSON(http.StatusOK, `{"result":[
			{"id":"`+testDocumentID+`","score":0.9,"payload":{"document_id":"`+testDocumentID+`","chunk_id":"`+testChunkID+`","filename":"doc.txt","page":1,"content":"first"}},
			{"id":"`+testChunkID+`","score":0.5,"payload":{"document_id":"`+testDocumentID+`","filename":"doc.txt","content":"second"}}
		]}`),
	}
	store := newTestStore(t, fake)

	results, err := store.Search(context.Background(), SearchRequest{
		Vector: []float32{1, 2, 3, 4},
		TopK:   3,
	})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}

	if len(results) != 2 {
		t.Fatalf("got %d results, want 2", len(results))
	}
	if results[0].Point.ID != testDocumentID {
		t.Errorf("first id = %q", results[0].Point.ID)
	}
	if results[0].Score != 0.9 {
		t.Errorf("first score = %v", results[0].Score)
	}
	if results[0].Point.Payload.Content != "first" {
		t.Errorf("first content = %q", results[0].Point.Payload.Content)
	}
	if results[0].Point.Payload.Page != 1 {
		t.Errorf("first page = %d", results[0].Point.Payload.Page)
	}

	requests := fake.snapshot()
	if len(requests) != 1 {
		t.Fatalf("got %d requests, want 1", len(requests))
	}
	req := requests[0]
	if req.method != http.MethodPost {
		t.Errorf("method = %s, want POST", req.method)
	}
	if req.path != "/collections/test_chunks/points/search" {
		t.Errorf("path = %q", req.path)
	}

	body := decodeJSON(t, req.body)
	if !reflect.DeepEqual(body["vector"], []any{float64(1), float64(2), float64(3), float64(4)}) {
		t.Errorf("vector = %#v", body["vector"])
	}
	if body["limit"] != float64(3) {
		t.Errorf("limit = %v, want 3", body["limit"])
	}
	if body["with_payload"] != true {
		t.Errorf("with_payload = %v, want true", body["with_payload"])
	}
	if _, ok := body["filter"]; ok {
		t.Errorf("filter should be omitted when no document IDs are given: %#v", body["filter"])
	}
}

func TestSearchWithDocumentFilter(t *testing.T) {
	fake := &fakeQdrant{respond: respondJSON(http.StatusOK, `{"result":[]}`)}
	store := newTestStore(t, fake)

	_, err := store.Search(context.Background(), SearchRequest{
		Vector:      []float32{1, 2, 3, 4},
		DocumentIDs: []string{strings.ToUpper(testDocumentID), "{" + testChunkID + "}"},
		TopK:        1,
	})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}

	body := decodeJSON(t, fake.snapshot()[0].body)
	filter := asMap(t, body["filter"])
	must := asSlice(t, filter["must"])
	if len(must) != 1 {
		t.Fatalf("got %d filter conditions, want 1", len(must))
	}
	condition := asMap(t, must[0])
	if condition["key"] != "document_id" {
		t.Errorf("filter key = %v, want document_id", condition["key"])
	}
	match := asMap(t, condition["match"])
	wantIDs := []any{testDocumentID, testChunkID}
	if !reflect.DeepEqual(match["any"], wantIDs) {
		t.Errorf("filter ids = %#v, want %#v", match["any"], wantIDs)
	}
}

func TestSearchValidation(t *testing.T) {
	tests := []struct {
		name    string
		request SearchRequest
		want    string
	}{
		{
			name:    "wrong vector size",
			request: SearchRequest{Vector: []float32{1, 2}, TopK: 1},
			want:    "query vector size is 2; expected 4",
		},
		{
			name:    "zero top k",
			request: SearchRequest{Vector: []float32{1, 2, 3, 4}},
			want:    "top_k must be positive",
		},
		{
			name:    "negative top k",
			request: SearchRequest{Vector: []float32{1, 2, 3, 4}, TopK: -1},
			want:    "top_k must be positive",
		},
		{
			name:    "invalid document id",
			request: SearchRequest{Vector: []float32{1, 2, 3, 4}, TopK: 1, DocumentIDs: []string{"nope"}},
			want:    "invalid document UUID",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeQdrant{}
			store := newTestStore(t, fake)

			_, err := store.Search(context.Background(), tt.request)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want substring %q", err, tt.want)
			}
			if got := len(fake.snapshot()); got != 0 {
				t.Errorf("got %d requests, want 0", got)
			}
		})
	}
}

func TestSearchErrors(t *testing.T) {
	tests := []struct {
		name    string
		respond func(http.ResponseWriter, *http.Request, []byte)
		want    string
	}{
		{
			name:    "server error",
			respond: respondJSON(http.StatusInternalServerError, `{"status":"boom"}`),
			want:    "Qdrant returned HTTP 500",
		},
		{
			name:    "malformed response",
			respond: respondJSON(http.StatusOK, `{not json`),
			want:    "decode Qdrant search response",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeQdrant{respond: tt.respond}
			store := newTestStore(t, fake)

			_, err := store.Search(context.Background(), SearchRequest{
				Vector: []float32{1, 2, 3, 4},
				TopK:   1,
			})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want substring %q", err, tt.want)
			}
		})
	}
}

func TestSearchEmptyResult(t *testing.T) {
	fake := &fakeQdrant{respond: respondJSON(http.StatusOK, `{"result":[]}`)}
	store := newTestStore(t, fake)

	results, err := store.Search(context.Background(), SearchRequest{
		Vector: []float32{1, 2, 3, 4},
		TopK:   1,
	})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if results == nil {
		t.Fatal("results is nil, want an empty slice")
	}
	if len(results) != 0 {
		t.Fatalf("got %d results, want 0", len(results))
	}
}

func TestDeleteByDocumentSuccess(t *testing.T) {
	fake := &fakeQdrant{respond: respondJSON(http.StatusOK, `{"status":"ok"}`)}
	store := newTestStore(t, fake)

	if err := store.DeleteByDocument(context.Background(), strings.ToUpper(testDocumentID)); err != nil {
		t.Fatalf("DeleteByDocument() error = %v", err)
	}

	requests := fake.snapshot()
	if len(requests) != 1 {
		t.Fatalf("got %d requests, want 1", len(requests))
	}
	req := requests[0]
	if req.method != http.MethodPost {
		t.Errorf("method = %s, want POST", req.method)
	}
	if req.path != "/collections/test_chunks/points/delete" {
		t.Errorf("path = %q", req.path)
	}
	if req.query != "wait=true" {
		t.Errorf("query = %q, want wait=true", req.query)
	}

	body := decodeJSON(t, req.body)
	filter := asMap(t, body["filter"])
	must := asSlice(t, filter["must"])
	if len(must) != 1 {
		t.Fatalf("got %d filter conditions, want 1", len(must))
	}
	condition := asMap(t, must[0])
	if condition["key"] != "document_id" {
		t.Errorf("filter key = %v", condition["key"])
	}
	match := asMap(t, condition["match"])
	if match["value"] != testDocumentID {
		t.Errorf("filter value = %v, want %q", match["value"], testDocumentID)
	}
}

func TestDeleteByDocumentErrors(t *testing.T) {
	t.Run("invalid uuid", func(t *testing.T) {
		fake := &fakeQdrant{}
		store := newTestStore(t, fake)

		err := store.DeleteByDocument(context.Background(), "not-a-uuid")
		if err == nil || !strings.Contains(err.Error(), "invalid document UUID") {
			t.Fatalf("error = %v, want invalid document UUID", err)
		}
		if got := len(fake.snapshot()); got != 0 {
			t.Errorf("got %d requests, want 0", got)
		}
	})

	t.Run("server error", func(t *testing.T) {
		fake := &fakeQdrant{respond: respondJSON(http.StatusBadRequest, `{"status":"bad"}`)}
		store := newTestStore(t, fake)

		err := store.DeleteByDocument(context.Background(), testDocumentID)
		if err == nil || !strings.Contains(err.Error(), "Qdrant returned HTTP 400") {
			t.Fatalf("error = %v, want Qdrant HTTP 400 error", err)
		}
	})
}

// itoa is a tiny helper to keep the table above readable without importing strconv
// purely for test fixture construction.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

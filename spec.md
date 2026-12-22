
## Evalutions

#### Run Design

Components
The following are the class desing for the pipelines
 - ModelProvider (calls embedding and model calls)
 - Chunker (generates chunks)
 - VectorStore (interface for vector db)
 - FileReader (all file i/o operations are done here)
 - EvalRunner (does all processing of evals ans so on)

File structure
```
document-rag/
│
├── cmd/
│   ├── api/
│   │   └── main.go
│   │
│   └── eval/
│       └── main.go
│
├── internal/
│   │
│   ├── modelprovider/
│   │   ├── provider.go
│   │   ├── embedding.go
│   │   └── generation.go
│   │
│   ├── chunker/
│   │   └── chunker.go
│   │
│   ├── vectorstore/
│   │   ├── vectorstore.go
│   │   └── qdrant.go
│   │
│   ├── filereader/
│   │   ├── reader.go
│   │   └── tika.go
│   │
│   └── evalrunner/
│       ├── runner.go
│       ├── dataset.go
│       ├── metrics.go
│       └── report.go
│
├── configs/
│   └── eval.yaml
│
├── datasets/
│   └── questions.json
│
├── results/
│
├── migrations/
├── scripts/
│
├── Makefile
├── Dockerfile
├── docker-compose.yml
└── go.mod
```

Type
File

EvalRunner
type Filename string
store map[Filename]File
chunker
vectorDB
File[] // cache read in memory for faster read
ReadFiles() -> []File
IngestAndProcessFiles() -> 
ReadFile() -> bytes|string
Runner()
    ReadFiles() // gets all the files from the dir, ignores if already present
    IngestAndProcessFiles() // 
Process(query)

Type
Chunk

Chunker (File, Embedder)
GenerateChunks() -> []Chunk

Embedder
type OllamaRequest
type OllamaResponse
Init (MODEL, ...params)
EmbedRequest(string) -> OllamaResponse, err
QueryRequest(string) -> OllamaResponse, err
Embed(OllamaRequest) -> OllamaResponse, err
Query(OllamaRequest) -> OllamaResponse, err

VectorDB
NewVectorDB()
Search()
Upsert()
Delete()
EnsureCollection()
/Users/srujan/repos/eval-runs
main

em Embedder
vdb VectorDB

fr FileReader (ch)
fr.ReadFiles()

Runner -> fr.Runner()

for ;; {
    userInput := fr.Process(query)
}


/out
list all files
create db entries, file_name will be the unique key
if not found in the unique key, push it into the array

run this in the worker that read every 2 seconds, cache for faster performance




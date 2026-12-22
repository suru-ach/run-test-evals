package main

func main() {}

/*
type OllamaRequest struct {
	Model		string		`json:"model"`
	Prompt		string		`json:"prompt"`
	Stream		bool		`json:"stream"`
}

type OllamaResponse struct {
	Response	string		`json:"response"`
	Done		bool		`json:"done"`
}

//OLLAMA_MODEL
//OLLAMA_HOST

func main() {

	model := os.Getenv("OLLAMA_MODEL")
	if model == "" {
		model = "qwen3:14b"
	}

	baseURL := os.Getenv("OLLAMA_HOST")
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}
	baseURL = strings.TrimRight(baseURL, "/")

	payload := OllamaRequest{
		Model: model,
		Prompt: "Give me a quote by Nietzsche.",
		Stream: false,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		panic(err)
	}

	resp, err := http.Post(
		baseURL+"/api/generate",
		"application/json",
		bytes.NewBuffer(body),
	)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		panic(fmt.Sprintf("Ollama returned: %s", resp.Status))
	}

	var result OllamaResponse

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		panic(err)
	}

	fmt.Println(result.Response)
}
*/


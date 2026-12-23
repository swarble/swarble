package models

// The AI providers whose models agents can use.
const (
	ProviderAnthropic = "anthropic"
	ProviderOpenAI    = "openai"
	ProviderGoogle    = "google"
	ProviderOllama    = "ollama"
)

// Provider is an AI provider, and how an admin set it up: the API key of the
// company, or for Ollama, which runs on a computer of the company's own,
// its address. The key itself never leaves the store but to a run.
type Provider struct {
	ID     string `json:"id"`    // e.g. "anthropic"; models name it so too, as in openai/gpt-5.2
	Name   string `json:"name"`  // e.g. "Anthropic"
	KeyEnv string `json:"-"`     // the environment variable that hands a runner its key; "" if it needs none
	Local  bool   `json:"local"` // it runs on a computer of the company's, at Address, and needs no key

	Added     bool   `json:"added"`      // an admin added it: gave it a key, or for a local one, its address
	HasKey    bool   `json:"has_key"`    // an admin gave it a key
	KeyHint   string `json:"key_hint"`   // enough of the key to tell which it is, e.g. "sk-ant-…4f2a"
	Address   string `json:"address"`    // where a local provider answers
	Ready     bool   `json:"ready"`      // agents can use it: it has a key, or needs none
	UpdatedBy string `json:"updated_by"` // who set it up last
	UpdatedAt int64  `json:"updated_at"` // Unix milliseconds; 0 if nobody has
}

// Providers are the AI providers Swarble knows, as they are before an admin
// sets them up.
var Providers = []Provider{
	{ID: ProviderAnthropic, Name: "Anthropic", KeyEnv: "ANTHROPIC_API_KEY"},
	{ID: ProviderOpenAI, Name: "OpenAI", KeyEnv: "OPENAI_API_KEY"},
	{ID: ProviderGoogle, Name: "Google", KeyEnv: "GOOGLE_GENERATIVE_AI_API_KEY"},
	{ID: ProviderOllama, Name: "Ollama", Local: true, Address: "http://127.0.0.1:11434"},
}

// ProviderByID returns provider id as Swarble knows it, and reports whether
// there is one.
func ProviderByID(id string) (Provider, bool) {
	for _, p := range Providers {
		if p.ID == id {
			return p, true
		}
	}
	return Provider{}, false
}

// MaxProviderKey is the longest API key Swarble keeps, in bytes.
const MaxProviderKey = 4096

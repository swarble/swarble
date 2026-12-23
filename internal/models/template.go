package models

// Template is an agent to start from: a folder in the repository's
// templates/, laid out as an agent's folder is (see Agent), whose AGENT.md
// also holds a Description and a Category. New agents copy its fields, and
// its skills, or those of them picked.
//
// Anyone can add one: a template is a folder of plain files, sent as a pull
// request.
type Template struct {
	ID           string   `json:"id"`          // its folder's name, e.g. "code-reviewer"
	Name         string   `json:"name"`        // e.g. "Code Reviewer"
	Title        string   `json:"title"`       // e.g. "Reviews pull requests"
	Description  string   `json:"description"` // what it does, for the person picking one
	Category     string   `json:"category"`    // the shelf it is on in the gallery, e.g. "Marketing"; "" for none
	Runner       string   `json:"runner"`
	Provider     string   `json:"provider"`
	Model        string   `json:"model"`
	Tools        []string `json:"tools"`
	Manager      bool     `json:"manager"` // an agent made from it is a manager (see Agent.Manager)
	Instructions string          `json:"instructions"`
	Skills       []TemplateSkill `json:"skills"`
}

// TemplateSkill is a skill of a template, as the person picking one sees it:
// without its instructions.
type TemplateSkill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Input       string `json:"input"`
}

package models

// File is a file or folder of the company's files, which every person and
// agent of the office shares: something an agent made, or someone gave.
type File struct {
	Path       string `json:"path"`        // its path in the company's files folder, with slashes, e.g. "reports/may.md"
	Name       string `json:"name"`        // its last part, e.g. "may.md"
	Dir        bool   `json:"dir"`         // it is a folder
	Size       int64  `json:"size"`        // in bytes; 0 for a folder
	ModifiedAt int64  `json:"modified_at"` // Unix milliseconds
}

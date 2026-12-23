package models

// Org is an organization: an office of its own, with its agents, people,
// memory, files and settings, which no other organization sees. Swarble
// keeps each in a database and a folder of its own (see store.Open): the
// home organization's, the first one made on the server, are the data
// folder itself; another one's are in the data folder's orgs/<ID>/.
//
// Swarble serves its home organization only, for now: the rest is how the
// data is laid out, so that more of them can come without changing it.
// People sign in to the server, and are members of organizations, with a
// role and a profile in each (see User).
type Org struct {
	ID        string `json:"id"`         // a random ID, such as 3f9a1c0b7e2d
	Name      string `json:"name"`       // the company's name, as its settings say
	Folder    string `json:"-"`          // its folder in the data folder: "" for the data folder itself
	Role      string `json:"role"`       // the role in it of the person who asked, where it is listed for them
	CreatedAt int64  `json:"created_at"` // Unix milliseconds
}

// OrgsFolder is the folder of the data folder that holds the organizations
// other than the home one, a folder each, named after its ID.
const OrgsFolder = "orgs"

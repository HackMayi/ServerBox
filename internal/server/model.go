package server

// Model preserves the persisted Server JSON fields and their original ordering.
type Model struct {
	ID, Name, Group, Host, User, Key string
	Port                             int
	Favorite                         bool
	AuthMode                         string `json:",omitempty"`
	JumpID                           string `json:",omitempty"`
}

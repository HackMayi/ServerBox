package server

type Repository interface {
	Load() ([]Model, error)
	Save([]Model) error
}

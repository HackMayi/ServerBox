package server

import "serverbox/internal/storage"

type JSONRepository struct {
	Store storage.JSONStore
}

var _ Repository = JSONRepository{}

func (r JSONRepository) Load() ([]Model, error) {
	list := []Model{}
	err := r.Store.Load("servers.json", &list)
	return list, err
}

func (r JSONRepository) Save(list []Model) error {
	return r.Store.Save("servers.json", list)
}

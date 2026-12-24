package server

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"serverbox/internal/storage"
)

func TestJSONRepository(t *testing.T) {
	dir := t.TempDir()
	repository := JSONRepository{Store: storage.JSONStore{Dir: dir}}
	list, err := repository.Load()
	if err != nil || list == nil || len(list) != 0 {
		t.Fatalf("missing document: %#v, %v", list, err)
	}
	want := []Model{{ID: "test", Name: "测试", Group: "group", Host: "host", User: "user", Key: "key.pem", Port: 22, Favorite: true}}
	if err := repository.Save(want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "servers.json"))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.MarshalIndent(want, "", "  ")
	if err != nil || !bytes.Equal(data, encoded) {
		t.Fatalf("JSON format changed: %s, %v", data, err)
	}
	list, err = repository.Load()
	if err != nil || len(list) != 1 || list[0] != want[0] {
		t.Fatalf("round trip: %#v, %v", list, err)
	}
	for _, tc := range []struct {
		name string
		list []Model
		json string
	}{
		{name: "empty", list: []Model{}, json: "[]"},
		{name: "nil", list: nil, json: "null"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := repository.Save(tc.list); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(dir, "servers.json"))
			if err != nil || string(data) != tc.json {
				t.Fatalf("%s, %v", data, err)
			}
			list, err := repository.Load()
			if err != nil || len(list) != 0 || (list == nil) != (tc.list == nil) {
				t.Fatalf("%#v, %v", list, err)
			}
		})
	}
}

func TestJSONRepositoryErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "servers.json")
	if err := os.WriteFile(path, []byte("invalid JSON"), 0600); err != nil {
		t.Fatal(err)
	}
	repository := JSONRepository{Store: storage.JSONStore{Dir: dir}}
	if _, err := repository.Load(); err == nil {
		t.Fatal("invalid JSON accepted")
	}
	repository.Store.Dir = path
	if err := repository.Save([]Model{}); err == nil {
		t.Fatal("save to a regular file succeeded")
	}
	if _, err := repository.Load(); err == nil {
		t.Fatal("load from a regular file succeeded")
	}
}

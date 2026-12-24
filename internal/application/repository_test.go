package application

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"serverbox/internal/server"
)

type repositoryStub struct {
	list    []server.Model
	loadErr error
	saveErr error
	loads   int
	saves   int
}

func (r *repositoryStub) Load() ([]server.Model, error) {
	r.loads++
	return r.list, r.loadErr
}

func (r *repositoryStub) Save(list []server.Model) error {
	r.saves++
	r.list = list
	return r.saveErr
}

func TestRepositoryInjection(t *testing.T) {
	failure := errors.New("repository failure")
	repository := &repositoryStub{list: []Server{{ID: "injected", Port: 22}}}
	dir := t.TempDir()
	a := NewWithRepository(dir, repository)
	list, err := a.Servers()
	if err != nil || len(list) != 1 || list[0].ID != "injected" || repository.loads != 1 {
		t.Fatalf("%#v, %v, loads=%d", list, err, repository.loads)
	}
	want := []Server{{ID: "saved", Key: "relative.pem"}}
	if err := a.Save(want); err != nil || repository.saves != 1 || repository.list[0] != want[0] {
		t.Fatalf("save: %v, %#v", err, repository)
	}
	if _, err := os.Stat(filepath.Join(dir, "servers.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("injected repository touched JSON: %v", err)
	}
	for _, key := range []string{"plain\nkey", "-----BEGIN PRIVATE KEY-----", pastedKeyPrefix + "invalid"} {
		if err := a.Save([]Server{{Key: key}}); err == nil || repository.saves != 1 {
			t.Fatalf("validation must precede repository: %v, saves=%d", err, repository.saves)
		}
	}
	repository.loadErr = failure
	if _, err := a.Servers(); err != failure {
		t.Fatalf("load error: %v", err)
	}
	repository.saveErr = failure
	if err := a.Save(want); err != failure {
		t.Fatalf("save error: %v", err)
	}
}

func TestRepositoryLazyDefault(t *testing.T) {
	for _, tc := range []struct {
		name   string
		create func(string) *Application
	}{
		{name: "literal", create: func(dir string) *Application { return &Application{dir: dir} }},
		{name: "constructor", create: New},
		{name: "nil injection", create: func(dir string) *Application { return NewWithRepository(dir, nil) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := tc.create(t.TempDir())
			var workers sync.WaitGroup
			for range 8 {
				workers.Go(func() {
					list, err := a.Servers()
					if err != nil || list == nil || len(list) != 0 {
						t.Errorf("initial load: %#v, %v", list, err)
					}
				})
			}
			workers.Wait()
			want := []Server{{ID: "default", Port: 22}}
			if err := a.Save(want); err != nil {
				t.Fatal(err)
			}
			list, err := a.Servers()
			if err != nil || len(list) != 1 || list[0] != want[0] {
				t.Fatalf("round trip: %#v, %v", list, err)
			}
		})
	}
}

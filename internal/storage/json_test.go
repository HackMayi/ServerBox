package storage

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestJSONStoreRoundTripAndFailurePreservesDocument(t *testing.T) {
	s := JSONStore{Dir: filepath.Join(t.TempDir(), "config")}
	got := []string{"unchanged"}
	if err := s.Load("missing.json", &got); err != nil || got[0] != "unchanged" {
		t.Fatal(got, err)
	}
	for _, value := range [][]string{{"first"}, {"replacement"}} {
		if err := s.Save("test.json", value); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Save("test.json", make(chan int)); err == nil {
		t.Fatal("accepted unmarshalable value")
	}
	if err := s.Load("test.json", &got); err != nil || len(got) != 1 || got[0] != "replacement" {
		t.Fatal(got, err)
	}
	files, _ := filepath.Glob(filepath.Join(s.Dir, ".config-*"))
	if len(files) != 0 {
		t.Fatal(files)
	}
	if err := os.WriteFile(filepath.Join(s.Dir, "broken.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Load("broken.json", &got); err == nil {
		t.Fatal("accepted invalid JSON")
	}
	for _, name := range []string{"", ".", "../escape", `..\escape`, filepath.Join(s.Dir, "absolute.json")} {
		if err := s.Save(name, got); err == nil {
			t.Fatal(name)
		}
	}
}

func TestConcurrentReadersSeeCompleteDocuments(t *testing.T) {
	s := JSONStore{Dir: t.TempDir()}
	if err := s.Save("test.json", []int{1, 1, 1}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 30 {
				var value []int
				if err := s.Load("test.json", &value); err != nil {
					t.Error(err)
					return
				}
				if len(value) != 3 || value[0] != value[1] || value[1] != value[2] {
					t.Error(value)
					return
				}
			}
		})
	}
	for i := range 30 {
		if err := s.Save("test.json", []int{i, i, i}); err != nil {
			t.Fatal(err)
		}
	}
	wg.Wait()
}

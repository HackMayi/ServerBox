package server

import (
	"encoding/json"
	"testing"
)

func TestPersistedModelContract(t *testing.T) {
	original := `{"ID":"id","Name":"name","Group":"group","Host":"host","User":"user","Key":"serverbox:dpapi:v1:encrypted","Port":22,"Favorite":true}`
	var model Model
	if err := json.Unmarshal([]byte(original), &model); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(model)
	if err != nil || string(data) != original {
		t.Fatal(string(data), err)
	}
}

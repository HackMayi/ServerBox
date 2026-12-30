package gateway

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Member struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Disabled  bool     `json:"disabled"`
	Servers   []string `json:"servers"`
	CreatedAt string   `json:"createdAt"`
}

type Device struct {
	ID        string `json:"id"`
	MemberID  string `json:"memberId"`
	Name      string `json:"name"`
	PublicKey string `json:"publicKey"`
	TokenHash string `json:"tokenHash"`
	CreatedAt string `json:"createdAt"`
}

type Target struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Group       string `json:"group"`
	Host        string `json:"host"`
	User        string `json:"user"`
	Port        int    `json:"port"`
	Fingerprint string `json:"fingerprint"`
	PrivateKey  string `json:"privateKey"`
}

type Invite struct {
	Token     string `json:"token"`
	MemberID  string `json:"memberId"`
	ExpiresAt string `json:"expiresAt"`
	Used      bool   `json:"used"`
}

type State struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	AdminTokenHash string   `json:"adminTokenHash"`
	Members        []Member `json:"members"`
	Devices        []Device `json:"devices"`
	Targets        []Target `json:"targets"`
	Invites        []Invite `json:"invites"`
}

type Store struct {
	mu   sync.Mutex
	dir  string
	path string
}

func OpenStore(dir string) (*Store, error) {
	if dir == "" {
		return nil, errors.New("gateway data directory required")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, path: filepath.Join(dir, "state.json")}
	if _, err := os.Stat(s.path); errors.Is(err, os.ErrNotExist) {
		if err := s.save(State{ID: rand.Text(), Name: "ServerBox Gateway", Members: []Member{}, Devices: []Device{}, Targets: []Target{}, Invites: []Invite{}}); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) Dir() string { return s.dir }

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Store) load() (State, error) {
	var state State
	data, err := os.ReadFile(s.path)
	if err != nil {
		return State{}, err
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, err
	}
	if state.Members == nil {
		state.Members = []Member{}
	}
	if state.Devices == nil {
		state.Devices = []Device{}
	}
	if state.Targets == nil {
		state.Targets = []Target{}
	}
	if state.Invites == nil {
		state.Invites = []Invite{}
	}
	return state, nil
}

func (s *Store) save(state State) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) View(fn func(State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.load()
	if err != nil {
		return err
	}
	return fn(state)
}

func (s *Store) Update(fn func(*State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.load()
	if err != nil {
		return err
	}
	if err := fn(&state); err != nil {
		return err
	}
	return s.save(state)
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

func findMember(state State, id string) (Member, bool) {
	for _, m := range state.Members {
		if m.ID == id {
			return m, true
		}
	}
	return Member{}, false
}

func findTarget(state State, id string) (Target, bool) {
	for _, t := range state.Targets {
		if t.ID == id {
			return t, true
		}
	}
	return Target{}, false
}

func findDeviceByKey(state State, key string) (Device, bool) {
	for _, d := range state.Devices {
		if d.PublicKey == key {
			return d, true
		}
	}
	return Device{}, false
}

func findDeviceByToken(state State, token string) (Device, bool) {
	hash := hashToken(token)
	for _, d := range state.Devices {
		if d.TokenHash == hash {
			return d, true
		}
	}
	return Device{}, false
}

func allowed(member Member, serverID string) bool {
	if member.Disabled {
		return false
	}
	for _, id := range member.Servers {
		if id == serverID {
			return true
		}
	}
	return false
}

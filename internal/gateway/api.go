package gateway

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

type activateRequest struct {
	Invite    string `json:"invite"`
	PublicKey string `json:"publicKey"`
	Device    string `json:"device"`
}

type memberRequest struct {
	Name    string   `json:"name"`
	Servers []string `json:"servers"`
}

type targetRequest struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Group       string `json:"group"`
	Host        string `json:"host"`
	User        string `json:"user"`
	Port        int    `json:"port"`
	Fingerprint string `json:"fingerprint"`
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/health", s.handleHealth)
	mux.HandleFunc("/v1/activate", s.handleActivate)
	mux.HandleFunc("/v1/me", s.handleMe)
	mux.HandleFunc("/v1/admin/status", s.admin(s.handleStatus))
	mux.HandleFunc("/v1/admin/members", s.admin(s.handleMembers))
	mux.HandleFunc("/v1/admin/members/", s.admin(s.handleMemberAction))
	mux.HandleFunc("/v1/admin/invites", s.admin(s.handleInvites))
	mux.HandleFunc("/v1/admin/servers", s.admin(s.handleServers))
	mux.HandleFunc("/v1/admin/sessions", s.admin(s.handleSessions))
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v)
}

func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimPrefix(h, "Bearer ")
	}
	return ""
}

func (s *Server) admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := bearer(r)
		ok := false
		_ = s.store.View(func(state State) error {
			ok = token != "" && state.AdminTokenHash == hashToken(token)
			return nil
		})
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "管理员认证失败"})
			return
		}
		next(w, r)
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	var state State
	_ = s.store.View(func(st State) error { state = st; return nil })
	writeJSON(w, 200, map[string]any{
		"ok": true, "id": state.ID, "name": state.Name, "fingerprint": s.tlsFP,
		"sshFingerprint": ssh.FingerprintSHA256(s.hostKey.PublicKey()),
		"channel":        s.cfg.Channel,
	})
}

func (s *Server) handleActivate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method"})
		return
	}
	var req activateRequest
	if readJSON(r, &req) != nil || req.Invite == "" || req.PublicKey == "" {
		writeJSON(w, 400, map[string]string{"error": "邀请或设备公钥无效"})
		return
	}
	if _, _, _, _, err := ssh.ParseAuthorizedKey([]byte(req.PublicKey)); err != nil {
		writeJSON(w, 400, map[string]string{"error": "设备公钥无效"})
		return
	}
	deviceToken := rand.Text() + rand.Text()
	var member Member
	var servers []Target
	err := s.store.Update(func(state *State) error {
		idx := -1
		for i, inv := range state.Invites {
			if inv.Token == req.Invite {
				idx = i
				break
			}
		}
		if idx < 0 || state.Invites[idx].Used {
			return errors.New("邀请无效或已使用")
		}
		if exp, err := time.Parse(time.RFC3339, state.Invites[idx].ExpiresAt); err != nil || time.Now().After(exp) {
			return errors.New("邀请已过期")
		}
		m, ok := findMember(*state, state.Invites[idx].MemberID)
		if !ok || m.Disabled {
			return errors.New("成员不可用")
		}
		state.Invites[idx].Used = true
		state.Devices = append(state.Devices, Device{ID: rand.Text(), MemberID: m.ID, Name: req.Device, PublicKey: strings.TrimSpace(req.PublicKey), TokenHash: hashToken(deviceToken), CreatedAt: now()})
		member = m
		for _, id := range m.Servers {
			if t, ok := findTarget(*state, id); ok {
				t.PrivateKey = ""
				servers = append(servers, t)
			}
		}
		return nil
	})
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"member": member, "token": deviceToken, "servers": servers, "sshFingerprint": ssh.FingerprintSHA256(s.hostKey.PublicKey())})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	token := bearer(r)
	var member Member
	var servers []Target
	err := s.store.View(func(state State) error {
		d, ok := findDeviceByToken(state, token)
		if !ok {
			return errors.New("设备未激活")
		}
		m, ok := findMember(state, d.MemberID)
		if !ok || m.Disabled {
			return errors.New("授权已禁用")
		}
		member = m
		for _, id := range m.Servers {
			if t, ok := findTarget(state, id); ok {
				t.PrivateKey = ""
				servers = append(servers, t)
			}
		}
		return nil
	})
	if err != nil {
		writeJSON(w, 401, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"member": member, "servers": servers})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	var state State
	_ = s.store.View(func(st State) error { state = st; return nil })
	writeJSON(w, 200, map[string]any{
		"id": state.ID, "name": state.Name, "members": len(state.Members), "servers": len(state.Targets),
		"sessions": s.Sessions(), "fingerprint": s.tlsFP, "sshFingerprint": ssh.FingerprintSHA256(s.hostKey.PublicKey()),
	})
}

func (s *Server) handleMembers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		var state State
		_ = s.store.View(func(st State) error { state = st; return nil })
		writeJSON(w, 200, state.Members)
	case http.MethodPost:
		var req memberRequest
		if readJSON(r, &req) != nil || strings.TrimSpace(req.Name) == "" {
			writeJSON(w, 400, map[string]string{"error": "成员名称无效"})
			return
		}
		m := Member{ID: rand.Text(), Name: strings.TrimSpace(req.Name), Servers: req.Servers, CreatedAt: now()}
		if m.Servers == nil {
			m.Servers = []string{}
		}
		if err := s.store.Update(func(state *State) error {
			state.Members = append(state.Members, m)
			return nil
		}); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, m)
	default:
		writeJSON(w, 405, map[string]string{"error": "method"})
	}
}

func (s *Server) handleMemberAction(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/v1/admin/members/")
	parts := strings.Split(path, "/")
	if len(parts) == 0 || parts[0] == "" {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	id := parts[0]
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}
	switch {
	case r.Method == http.MethodPost && action == "disable":
		if err := s.setDisabled(id, true); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		kicked := s.KickMember(id)
		writeJSON(w, 200, map[string]any{"disabled": true, "kicked": kicked})
	case r.Method == http.MethodPost && action == "enable":
		if err := s.setDisabled(id, false); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"disabled": false})
	case (r.Method == http.MethodPost && action == "delete") || (r.Method == http.MethodDelete && action == ""):
		if err := s.deleteMember(id); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		kicked := s.KickMember(id)
		writeJSON(w, 200, map[string]any{"deleted": true, "kicked": kicked})
	case r.Method == http.MethodPost && action == "grant":
		var req memberRequest
		if readJSON(r, &req) != nil {
			writeJSON(w, 400, map[string]string{"error": "授权无效"})
			return
		}
		if err := s.store.Update(func(state *State) error {
			for i, m := range state.Members {
				if m.ID == id {
					state.Members[i].Servers = req.Servers
					return nil
				}
			}
			return errors.New("成员不存在")
		}); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	default:
		writeJSON(w, 404, map[string]string{"error": "not found"})
	}
}

func (s *Server) deleteMember(id string) error {
	return s.store.Update(func(state *State) error {
		found := false
		members := state.Members[:0]
		for _, m := range state.Members {
			if m.ID == id {
				found = true
				continue
			}
			members = append(members, m)
		}
		if !found {
			return errors.New("成员不存在")
		}
		state.Members = members
		devices := state.Devices[:0]
		for _, d := range state.Devices {
			if d.MemberID != id {
				devices = append(devices, d)
			}
		}
		state.Devices = devices
		invites := state.Invites[:0]
		for _, inv := range state.Invites {
			if inv.MemberID != id {
				invites = append(invites, inv)
			}
		}
		state.Invites = invites
		return nil
	})
}

func (s *Server) setDisabled(id string, disabled bool) error {
	return s.store.Update(func(state *State) error {
		for i, m := range state.Members {
			if m.ID == id {
				state.Members[i].Disabled = disabled
				return nil
			}
		}
		return errors.New("成员不存在")
	})
}

func (s *Server) handleInvites(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method"})
		return
	}
	var req struct {
		MemberID string `json:"memberId"`
		Hours    int    `json:"hours"`
	}
	if readJSON(r, &req) != nil || req.MemberID == "" {
		writeJSON(w, 400, map[string]string{"error": "成员无效"})
		return
	}
	if req.Hours <= 0 {
		req.Hours = 72
	}
	inv := Invite{Token: rand.Text() + rand.Text(), MemberID: req.MemberID, ExpiresAt: time.Now().UTC().Add(time.Duration(req.Hours) * time.Hour).Format(time.RFC3339)}
	if err := s.store.Update(func(state *State) error {
		m, ok := findMember(*state, req.MemberID)
		if !ok || m.Disabled {
			return errors.New("成员不可用")
		}
		state.Invites = append(state.Invites, inv)
		return nil
	}); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, inv)
}

func (s *Server) handleServers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		var out []Target
		_ = s.store.View(func(state State) error {
			for _, t := range state.Targets {
				t.PrivateKey = ""
				out = append(out, t)
			}
			return nil
		})
		if out == nil {
			out = []Target{}
		}
		writeJSON(w, 200, out)
	case http.MethodPost:
		var req targetRequest
		if readJSON(r, &req) != nil || req.Host == "" || req.User == "" || req.Port < 1 {
			writeJSON(w, 400, map[string]string{"error": "服务器信息不完整"})
			return
		}
		if req.ID == "" {
			req.ID = rand.Text()
		}
		priv, pub, err := newTargetKey()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		t := Target{ID: req.ID, Name: req.Name, Group: req.Group, Host: req.Host, User: req.User, Port: req.Port, Fingerprint: req.Fingerprint, PrivateKey: priv}
		if err := s.store.Update(func(state *State) error {
			for i, old := range state.Targets {
				if old.ID == t.ID {
					state.Targets[i] = t
					return nil
				}
			}
			state.Targets = append(state.Targets, t)
			return nil
		}); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"server": Target{ID: t.ID, Name: t.Name, Group: t.Group, Host: t.Host, User: t.User, Port: t.Port, Fingerprint: t.Fingerprint}, "publicKey": strings.TrimSpace(pub)})
	default:
		writeJSON(w, 405, map[string]string{"error": "method"})
	}
}

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.Sessions())
}

package application

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

const operationsTargetLimit = 50

func operationConnectError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, keyLocked) || strings.Contains(err.Error(), "KEY_LOCKED") {
		return "私钥需要口令，请先单独连接该服务器并解锁"
	}
	if errors.Is(err, needSecret) || strings.Contains(err.Error(), "NEED_SECRET") {
		return "需要登录密码，请先单独连接该服务器并记住密码"
	}
	return err.Error()
}

func (a *Application) findLiveServerSession(s Server) (*session, string) {
	var found *session
	var id string
	a.sessions.Range(func(k, v any) bool {
		sess := v.(*session)
		if sess.shared || sess.temporary || sess.ended.Load() || sess.client == nil {
			return true
		}
		if sess.target.ID == s.ID && sess.target.Host == s.Host && sess.target.User == s.User && sess.target.Port == s.Port {
			found = sess
			id = k.(string)
			return false
		}
		return true
	})
	return found, id
}

func (a *Application) openOperationSession(s Server) (*session, string, bool, error) {
	return a.openOperationSessionAuth(s, "")
}

func (a *Application) openOperationSessionAuth(s Server, secret string) (*session, string, bool, error) {
	if live, id := a.findLiveServerSession(s); live != nil {
		return live, id, false, nil
	}
	if s.Host == "" || strings.ContainsAny(s.Host, " \r\n\t/\\") || s.User == "" || s.Port < 1 || s.Port > 65535 {
		return nil, "", false, errors.New("请检查地址、端口和用户名")
	}
	if gatewayServer(s) {
		client, parents, err := a.dialGatewaySSH(s)
		if err != nil {
			return nil, "", false, err
		}
		id := "operation-" + operationID()
		halt := make(chan struct{})
		current := &session{target: s, client: client, parents: parents, temporary: true, halt: halt}
		a.sessions.Store(id, current)
		go current.heartbeat(halt, 15*time.Second, 10*time.Second)
		return current, id, true, nil
	}
	chain, err := a.jumpChain(s)
	if err != nil {
		return nil, "", false, err
	}
	parents := []*ssh.Client{}
	ok := false
	defer func() {
		if !ok {
			for i := len(parents) - 1; i >= 0; i-- {
				parents[i].Close()
			}
		}
	}()
	var upstream *ssh.Client
	for _, hop := range chain {
		client, _, _, err := a.dialSSH(hop, "", true, upstream)
		if err != nil {
			if err == needSecret {
				err = errors.New("缺少有效的已保存密码，请先单独连接此跳板并加密记住密码")
			}
			if err == keyLocked {
				err = errors.New("缺少有效的已保存私钥口令，请先单独连接此跳板并加密记住口令")
			}
			return nil, "", false, fmt.Errorf("JUMP_AUTH: 跳板 %s (%s@%s:%d)：%w", hop.Name, hop.User, hop.Host, hop.Port, err)
		}
		parents = append(parents, client)
		upstream = client
	}
	client, _, _, err := a.dialSSH(s, secret, secret == "", upstream)
	if err != nil {
		return nil, "", false, err
	}
	id := "operation-" + operationID()
	halt := make(chan struct{})
	current := &session{target: s, client: client, parents: parents, temporary: true, halt: halt}
	a.sessions.Store(id, current)
	ok = true
	go current.heartbeat(halt, 15*time.Second, 10*time.Second)
	return current, id, true, nil
}

func (a *Application) closeTemporarySessions(ids []string) {
	for _, id := range ids {
		if strings.HasPrefix(id, "operation-") {
			a.Close(id)
		}
	}
}

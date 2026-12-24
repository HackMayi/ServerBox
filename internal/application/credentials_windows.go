package application

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	platform "serverbox/internal/platform/windows"
)

func credentialBinding(s Server) (string, []byte) {
	data, _ := json.Marshal([]any{"ServerBox/v1", s.ID, s.User, s.Host, s.Port, s.Key})
	hash := sha256.Sum256(data)
	return fmt.Sprintf("credential-%x.json", hash), hash[:]
}

func dpapi(data, entropy []byte, protect bool) ([]byte, error) {
	return platform.DPAPI(data, entropy, protect)
}

func (a *Application) saveCredential(s Server, secret string) error {
	if s.ID == "" || a.dir == "" {
		return errors.New("保存凭据需要服务器 ID 和配置目录")
	}
	name, binding := credentialBinding(s)
	plain := []byte(secret)
	defer clear(plain)
	cipher, err := dpapi(plain, binding, true)
	if err != nil {
		return errors.New("Windows 无法加密凭据")
	}
	a.files.Lock()
	defer a.files.Unlock()
	if err := a.save(name, cipher); err != nil {
		return errors.New("无法保存加密凭据")
	}
	return nil
}

func (a *Application) RememberLogin(s Server, secret string) error {
	if authMode(s) != "pass"+"word" || s.Key != "" || s.Host == "" || s.User == "" || s.Port < 1 || s.Port > 65535 || secret == "" {
		return errors.New("请填写密码登录信息")
	}
	return a.saveCredential(s, secret)
}

func (a *Application) savedCredential(s Server) (string, error) {
	if s.ID == "" || a.dir == "" {
		return "", nil
	}
	name, binding := credentialBinding(s)
	var cipher []byte
	a.files.Lock()
	err := a.load(name, &cipher)
	a.files.Unlock()
	if err != nil || len(cipher) == 0 {
		return "", err
	}
	plain, err := dpapi(cipher, binding, false)
	defer clear(plain)
	return string(plain), err
}

func (a *Application) Forget(s Server) error {
	if s.ID == "" || a.dir == "" {
		return nil
	}
	name, _ := credentialBinding(s)
	a.files.Lock()
	defer a.files.Unlock()
	if err := os.Remove(filepath.Join(a.dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("无法移除已保存的凭据")
	}
	return nil
}

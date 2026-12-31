package application

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"strings"

	"golang.org/x/crypto/ssh"
)

const gatewayKeyPrefix = "serverbox:gateway:v1:"

type GatewayProfile struct {
	Role           string `json:"role"`
	Name           string `json:"name"`
	URL            string `json:"url"`
	SSHHost        string `json:"sshHost"`
	SSHPort        int    `json:"sshPort"`
	TLSFingerprint string `json:"tlsFingerprint"`
	SSHFingerprint string `json:"sshFingerprint"`
	AdminToken     string `json:"adminToken,omitempty"`
	DeviceToken    string `json:"deviceToken,omitempty"`
	DeviceKey      string `json:"deviceKey,omitempty"`
	MemberID       string `json:"memberId,omitempty"`
	MemberName     string `json:"memberName,omitempty"`
	DeployServerID string `json:"deployServerId,omitempty"`
	DeployDir      string `json:"deployDir,omitempty"`
	HTTPSPort      int    `json:"httpsPort,omitempty"`
	Channel        string `json:"channel,omitempty"`
}

type GatewayStatus struct {
	Configured bool             `json:"configured"`
	Online     bool             `json:"online"`
	Profile    GatewayProfile   `json:"profile"`
	Members    []gatewayMember  `json:"members"`
	Servers    []gatewayTarget  `json:"servers"`
	Sessions   []gatewaySession `json:"sessions"`
	Error      string           `json:"error,omitempty"`
	AppChannel string           `json:"appChannel"`
}

type gatewayMember struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Disabled bool     `json:"disabled"`
	Servers  []string `json:"servers"`
}

type gatewayTarget struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Group string `json:"group"`
	Host  string `json:"host"`
	User  string `json:"user"`
	Port  int    `json:"port"`
}

type gatewaySession struct {
	ID       string `json:"id"`
	MemberID string `json:"memberId"`
	ServerID string `json:"serverId"`
	Started  string `json:"started"`
}

type AccessPackage struct {
	Format         string `json:"format"`
	Version        int    `json:"version"`
	Name           string `json:"name"`
	URL            string `json:"url"`
	SSHHost        string `json:"sshHost"`
	SSHPort        int    `json:"sshPort"`
	TLSFingerprint string `json:"tlsFingerprint"`
	SSHFingerprint string `json:"sshFingerprint"`
	Invite         string `json:"invite"`
	MemberName     string `json:"memberName"`
	Channel        string `json:"channel,omitempty"`
}

func (a *Application) loadGateway() (GatewayProfile, error) {
	var p GatewayProfile
	err := a.load("gateway.json", &p)
	return p, err
}

func (a *Application) saveGateway(p GatewayProfile) error {
	return a.save("gateway.json", p)
}

func protectLocal(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	cipher, err := dpapi([]byte(plain), []byte("ServerBox/gateway/v1"), true)
	if err != nil {
		return "", err
	}
	return gatewayKeyPrefix + base64.StdEncoding.EncodeToString(cipher), nil
}

func unlockLocal(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if !strings.HasPrefix(value, gatewayKeyPrefix) {
		return value, nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, gatewayKeyPrefix))
	if err != nil {
		return "", err
	}
	plain, err := dpapi(raw, []byte("ServerBox/gateway/v1"), false)
	if err != nil {
		return "", errors.New("无法解密网关凭据，请使用原 Windows 账户")
	}
	return string(plain), nil
}

func newDeviceKey() (privatePEM, publicAuthorized string, err error) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	block, err := ssh.MarshalPrivateKey(key, "serverbox-device")
	if err != nil {
		return "", "", err
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		return "", "", err
	}
	return string(pem.EncodeToMemory(block)), string(ssh.MarshalAuthorizedKey(signer.PublicKey())), nil
}

func publicProfile(p GatewayProfile) GatewayProfile {
	p.AdminToken, p.DeviceToken, p.DeviceKey = "", "", ""
	return p
}

func encodeAccess(p AccessPackage) ([]byte, error) {
	p.Format, p.Version = "ServerBoxAccess", 1
	return json.MarshalIndent(p, "", "  ")
}

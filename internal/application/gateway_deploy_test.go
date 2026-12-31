package application

import (
	"crypto/ed25519"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestGatewayBootScript(t *testing.T) {
	script := gatewayBootScript("/opt/serverbox-gateway", gatewayEditionFor("release"))
	for _, want := range []string{"systemctl enable docker", "serverbox-gateway.service", "@reboot", "/opt/serverbox-gateway"} {
		if !strings.Contains(script, want) {
			t.Fatalf("missing %q in %s", want, script)
		}
	}
	dev := gatewayBootScript("/opt/serverbox-gateway-dev", gatewayEditionFor("dev"))
	for _, want := range []string{"serverbox-gateway-dev.service", "/opt/serverbox-gateway-dev", "serverbox-gateway-dev"} {
		if !strings.Contains(dev, want) {
			t.Fatalf("missing %q in %s", want, dev)
		}
	}
}

func TestEmitGatewayDeployWithoutContext(t *testing.T) {
	a := New(t.TempDir())
	a.emitGatewayDeploy("正在连接部署服务器", nil, false, "")
}

func TestSessionExecTimeout(t *testing.T) {
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	cfg := &ssh.ServerConfig{NoClientAuth: true}
	cfg.AddHostKey(signer)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, channels, reqs, err := ssh.NewServerConn(conn, cfg)
		if err != nil {
			return
		}
		go ssh.DiscardRequests(reqs)
		for ch := range channels {
			stream, requests, err := ch.Accept()
			if err != nil {
				return
			}
			go func() {
				defer stream.Close()
				for r := range requests {
					r.Reply(r.Type == "exec", nil)
				}
			}()
			go io.Copy(io.Discard, stream)
		}
	}()
	client, err := ssh.Dial("tcp", ln.Addr().String(), &ssh.ClientConfig{
		User:            "tester",
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         3 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	a := New(t.TempDir())
	start := time.Now()
	_, err = a.sessionExecTimeout(&session{client: client}, "sleep 30", 400*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "超时") {
		t.Fatalf("expected timeout, got %v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("timeout took too long")
	}
}

func TestResolveDeployTarget(t *testing.T) {
	a := New(t.TempDir())
	if err := a.Save([]Server{{
		ID: "saved", Name: "prod", Host: "10.0.0.8", User: "root", Port: 22, AuthMode: "agent",
	}}); err != nil {
		t.Fatal(err)
	}

	target, err := a.resolveDeployTarget(GatewayDeployRequest{ServerID: "saved"})
	if err != nil || target.ID != "saved" || target.Host != "10.0.0.8" {
		t.Fatalf("saved: %#v %v", target, err)
	}

	if _, err := a.resolveDeployTarget(GatewayDeployRequest{}); err == nil || !strings.Contains(err.Error(), "手动填写") {
		t.Fatalf("empty: %v", err)
	}
	if _, err := a.resolveDeployTarget(GatewayDeployRequest{ServerID: "missing"}); err == nil {
		t.Fatal("missing server should fail")
	}

	target, err = a.resolveDeployTarget(GatewayDeployRequest{
		Host: "gw.example", User: "deploy", Port: 2222, AuthMode: "agent",
	})
	if err != nil || target.Host != "gw.example" || target.User != "deploy" || target.Port != 2222 || target.ID != "deploy-manual" {
		t.Fatalf("manual: %#v %v", target, err)
	}

	if _, err := a.resolveDeployTarget(GatewayDeployRequest{Host: "gw.example", User: "deploy", AuthMode: "key"}); err == nil {
		t.Fatal("manual key without key should fail")
	}

	target, err = a.resolveDeployTarget(GatewayDeployRequest{
		Host: "gw.example", User: "deploy", AuthMode: "password",
	})
	if err != nil || target.AuthMode != "pass"+"word" {
		t.Fatalf("password alias: %#v %v", target, err)
	}
}

package main

import (
	"flag"
	"fmt"
	"os"

	"serverbox/internal/gateway"
)

func main() {
	data := flag.String("data", env("SERVERBOX_GATEWAY_DATA", "/data"), "数据目录")
	httpsAddr := flag.String("https", env("SERVERBOX_GATEWAY_HTTPS", ":8443"), "HTTPS 监听地址")
	sshAddr := flag.String("ssh", env("SERVERBOX_GATEWAY_SSH", ":2222"), "SSH 监听地址")
	name := flag.String("name", env("SERVERBOX_GATEWAY_NAME", "ServerBox Gateway"), "网关名称")
	host := flag.String("host", env("SERVERBOX_GATEWAY_HOST", ""), "证书主机名或 IP")
	admin := flag.String("admin-token", env("SERVERBOX_GATEWAY_ADMIN_TOKEN", ""), "管理员令牌")
	flag.Parse()
	srv, err := gateway.New(gateway.Config{DataDir: *data, HTTPSAddr: *httpsAddr, SSHAddr: *sshAddr, Name: *name, Host: *host, AdminToken: *admin})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := srv.ListenAndServe(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

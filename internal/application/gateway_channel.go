package application

import (
	"errors"
	"strings"
)

type gatewayEdition struct {
	Channel   string
	Name      string
	Dir       string
	Container string
	Unit      string
	HTTPSPort int
	SSHPort   int
}

func gatewayEditionFor(channel string) gatewayEdition {
	if normalizeGatewayChannel(channel) == "dev" {
		return gatewayEdition{
			Channel:   "dev",
			Name:      "ServerBox Gateway Dev",
			Dir:       "/opt/serverbox-gateway-dev",
			Container: "serverbox-gateway-dev",
			Unit:      "serverbox-gateway-dev.service",
			HTTPSPort: 8444,
			SSHPort:   2223,
		}
	}
	return gatewayEdition{
		Channel:   "release",
		Name:      "ServerBox Gateway",
		Dir:       "/opt/serverbox-gateway",
		Container: "serverbox-gateway",
		Unit:      "serverbox-gateway.service",
		HTTPSPort: 8443,
		SSHPort:   2222,
	}
}

func gatewayEditionForApp() gatewayEdition {
	if ProductDevelopment() {
		return gatewayEditionFor("dev")
	}
	return gatewayEditionFor("release")
}

func normalizeGatewayChannel(channel string) string {
	if strings.EqualFold(strings.TrimSpace(channel), "dev") {
		return "dev"
	}
	return "release"
}

func reportedGatewayChannel(channel string) string {
	channel = strings.TrimSpace(channel)
	if channel == "" {
		return ""
	}
	return normalizeGatewayChannel(channel)
}

func gatewayChannelMismatch(remote string) error {
	got := reportedGatewayChannel(remote)
	if got == "" {
		return nil
	}
	want := gatewayEditionForApp().Channel
	if got == want {
		return nil
	}
	if want == "dev" {
		return errors.New("这是正式版网关，开发版不能连接。请改用正式版 ServerBox，或部署开发版网关")
	}
	return errors.New("这是开发版网关，正式版不能连接。请改用开发版 ServerBox")
}

func gatewayContainerName(p GatewayProfile) string {
	if p.Channel != "" {
		return gatewayEditionFor(p.Channel).Container
	}
	if strings.Contains(p.DeployDir, "serverbox-gateway-dev") {
		return gatewayEditionFor("dev").Container
	}
	return gatewayEditionFor("release").Container
}

func applyGatewayDeployDefaults(req *GatewayDeployRequest) {
	edition := gatewayEditionForApp()
	if req.Name == "" {
		req.Name = edition.Name
	}
	if req.Dir == "" {
		req.Dir = edition.Dir
	}
	if req.HTTPSPort == 0 {
		req.HTTPSPort = edition.HTTPSPort
	}
	if req.SSHPort == 0 {
		req.SSHPort = edition.SSHPort
	}
}

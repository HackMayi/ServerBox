package application

import "testing"

func TestGatewayEditionDefaults(t *testing.T) {
	release := gatewayEditionFor("release")
	dev := gatewayEditionFor("dev")
	if release.Dir == dev.Dir || release.Container == dev.Container || release.HTTPSPort == dev.HTTPSPort || release.SSHPort == dev.SSHPort {
		t.Fatal("dev and release gateways must use distinct defaults")
	}
	if gatewayEditionForApp().Channel != normalizeGatewayChannel(map[bool]string{true: "dev", false: "release"}[ProductDevelopment()]) {
		t.Fatal(gatewayEditionForApp().Channel)
	}
}

func TestGatewayChannelMismatch(t *testing.T) {
	if err := gatewayChannelMismatch(""); err != nil {
		t.Fatal(err)
	}
	if err := gatewayChannelMismatch(gatewayEditionForApp().Channel); err != nil {
		t.Fatal(err)
	}
	other := "dev"
	if ProductDevelopment() {
		other = "release"
	}
	if err := gatewayChannelMismatch(other); err == nil {
		t.Fatal("expected channel mismatch")
	}
}

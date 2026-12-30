package main

import (
	"reflect"
	"serverbox/internal/application"
	"testing"
)

func TestWailsPromotedMethodContract(t *testing.T) {
	a := &App{Application: application.New(t.TempDir())}
	typ := reflect.TypeOf(a)
	if typ.Elem().String() != "main.App" {
		t.Fatal(typ)
	}
	expected := []string{"AddTunnel", "AlertCheck", "AlertDesktop", "BackupExport", "BackupExportEncrypted", "BackupHistory", "BackupOpen", "BackupOpenEncrypted", "BackupRestore", "Close", "CloseToTray", "Connect", "ContainerShell", "DeleteTunnel", "DockerAction", "DockerContainers", "DockerImages", "DockerInspect", "DockerStats", "DockerSwarmAction", "DockerSwarmList", "DockerSwarmRole", "EditorOpen", "EditorSave", "Forget", "Input", "InstallProductUpdate", "Latency", "ListPorts", "ListProcesses", "ListServices", "ListTunnels", "Metrics", "Open", "PickKey", "ProcessArgs", "ProcessDetail", "ProtectKey", "Read", "ReadLogs", "ReadServiceLogs", "RememberLogin", "Resize", "SFTPCreate", "SFTPDelete", "SFTPDownload", "SFTPDownloadBatch", "SFTPHome", "SFTPList", "SFTPRename", "SFTPTaskAction", "SFTPTasks", "SFTPUpload", "SFTPUploadBatch", "SFTPUploadDrop", "Save", "SaveLogs", "Servers", "ServiceAction", "ServiceConfig", "SetCloseToTray", "SignalProcess", "StartLogs", "StartServiceLogs", "StartTunnel", "StopLogs", "StopServiceLogs", "StopTunnel"}
	for _, name := range expected {
		method, ok := typ.MethodByName(name)
		if !ok || !reflect.ValueOf(a).MethodByName(name).IsValid() {
			t.Fatal(name)
		}
		original, ok := reflect.TypeOf(a.Application).MethodByName(name)
		if !ok || method.Type.NumIn() != original.Type.NumIn() || method.Type.NumOut() != original.Type.NumOut() {
			t.Fatal(name)
		}
		for i := 1; i < method.Type.NumIn(); i++ {
			if method.Type.In(i) != original.Type.In(i) {
				t.Fatal(name)
			}
		}
		for i := 0; i < method.Type.NumOut(); i++ {
			if method.Type.Out(i) != original.Type.Out(i) {
				t.Fatal(name)
			}
		}
	}
	if len(expected) != 68 {
		t.Fatal(len(expected))
	}
}

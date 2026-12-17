//go:build linux

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLinuxPathsAndInstanceLock(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if path := configFilePath(); path != filepath.Join(dir, "windtt", "windtt_config.json") {
		t.Fatalf("configFilePath = %q", path)
	}
	unlock, err := lockAppInstance()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unlock)
	if duplicateUnlock, err := lockAppInstance(); err == nil {
		duplicateUnlock()
		t.Fatal("duplicate instance acquired the lock")
	}
	unlock()
	reopen, err := lockAppInstance()
	if err != nil {
		t.Fatal(err)
	}
	reopen()
}

func TestLinuxNativeDialogMessage(t *testing.T) {
	if message := nativeDialogMessage("Профиль 50%"); message != "Профиль 50%%" {
		t.Fatalf("escaped message = %q", message)
	}
}

func TestLinuxExtractedClientIsPrivate(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	client, err := extractClientExe([]byte("#!/bin/sh\nexit 0\n"))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(client) != "wdtt-client" {
		t.Fatalf("client path = %q", client)
	}
	dir, err := os.Stat(filepath.Dir(client))
	if err != nil {
		t.Fatal(err)
	}
	if dir.Mode().Perm() != 0o700 {
		t.Fatalf("client directory permissions = %o", dir.Mode().Perm())
	}
	if err := exec.Command(client).Run(); err != nil {
		t.Fatal(err)
	}
}

func TestGNOMEProxyRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GSETTINGS_BACKEND", "keyfile")
	t.Setenv("XDG_CURRENT_DESKTOP", "ubuntu:GNOME")
	if !sysProxySupported() {
		t.Skip("GNOME GSettings schemas unavailable")
	}

	run := func(args ...string) string {
		t.Helper()
		output, err := exec.Command("gsettings", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("gsettings %v: %v\n%s", args, err, output)
		}
		return string(output)
	}
	run("set", gnomeProxySchema, "mode", "'auto'")
	run("set", gnomeProxySchema+".socks", "host", "'previous.example'")
	run("set", gnomeProxySchema+".http", "use-authentication", "true")
	before, err := sysProxyRead()
	if err != nil {
		t.Fatal(err)
	}
	if err := sysProxyApplyStatic("203.0.113.1:8080", ""); err == nil {
		t.Fatal("applied a non-loopback proxy")
	}
	if err := sysProxyApplyStatic("127.0.0.1:18181", ""); err != nil {
		t.Fatal(err)
	}
	if got := run("get", gnomeProxySchema, "mode"); got != "'manual'\n" {
		t.Fatalf("proxy mode = %q", got)
	}
	if got := run("get", gnomeProxySchema+".https", "port"); got != "18181\n" {
		t.Fatalf("HTTPS port = %q", got)
	}
	if got := run("get", gnomeProxySchema+".socks", "host"); got != "''\n" {
		t.Fatalf("SOCKS host = %q", got)
	}
	if err := sysProxyRestore(sysProxySnapshot{GNOME: []byte(`{":mode":"'none'"}`)}); err == nil {
		t.Fatal("restored an incomplete snapshot")
	}
	if err := sysProxyRestore(before); err != nil {
		t.Fatal(err)
	}
	after, err := sysProxyRead()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("settings changed from %s to %s", before.GNOME, after.GNOME)
	}
}

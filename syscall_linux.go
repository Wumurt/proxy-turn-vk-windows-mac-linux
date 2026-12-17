package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func sysProcAttr() *syscall.SysProcAttr {
	// The engine exits on STOP or SIGTERM, and keeps running after stdin EOF.
	return &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
}
func gpuSupported() bool             { return false }
func inetNotify()                    {}
func lookupProcessByPort(int) string { return "" }

const gnomeProxySchema = "org.gnome.system.proxy"

type gsettingsProxyKey struct {
	schemaSuffix string
	name         string
}

// Keep mode last so a switch to manual mode takes effect after the endpoints.
var gnomeProxyKeys = []gsettingsProxyKey{
	{".http", "host"}, {".http", "port"}, {".http", "use-authentication"},
	{".https", "host"}, {".https", "port"},
	{".ftp", "host"}, {".socks", "host"},
	{"", "ignore-hosts"}, {"", "mode"},
}

func (k gsettingsProxyKey) id() string { return k.schemaSuffix + ":" + k.name }

func (k gsettingsProxyKey) run(ctx context.Context, action string, values ...string) (string, error) {
	args := append([]string{action, gnomeProxySchema + k.schemaSuffix, k.name}, values...)
	cmd := exec.CommandContext(ctx, "gsettings", args...)
	if action == "set" {
		// GLib can report a failed dconf write on stderr with a zero exit status.
		output, err := cmd.CombinedOutput()
		if err != nil || len(output) != 0 {
			return "", fmt.Errorf("gsettings set %s: %v %s", k.id(), err, strings.TrimSpace(string(output)))
		}
		return "", nil
	}
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("gsettings %s %s: %w", action, k.id(), err)
	}
	return strings.TrimSpace(string(output)), nil
}

func sysProxySupported() bool {
	for _, desktop := range strings.Split(os.Getenv("XDG_CURRENT_DESKTOP"), ":") {
		if strings.EqualFold(desktop, "GNOME") {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			mode := gnomeProxyKeys[len(gnomeProxyKeys)-1]
			value, err := mode.run(ctx, "writable")
			return err == nil && value == "true"
		}
	}
	return false
}

func sysProxyRead() (sysProxySnapshot, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	values := make(map[string]string, len(gnomeProxyKeys))
	for _, key := range gnomeProxyKeys {
		value, err := key.run(ctx, "get")
		if err != nil {
			return sysProxySnapshot{}, err
		}
		values[key.id()] = value
	}
	data, err := json.Marshal(values)
	return sysProxySnapshot{GNOME: data}, err
}

func sysProxyApplyStatic(server, _ string) error {
	host, port, err := net.SplitHostPort(server)
	if err != nil {
		return err
	}
	portNumber, err := strconv.ParseUint(port, 10, 16)
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() || err != nil || portNumber == 0 {
		return errors.New("некорректный адрес локального прокси")
	}
	values := map[string]string{
		".http:host":               strconv.Quote(host),
		".http:port":               strconv.FormatUint(portNumber, 10),
		".http:use-authentication": "false",
		".https:host":              strconv.Quote(host),
		".https:port":              strconv.FormatUint(portNumber, 10),
		".ftp:host":                "''",
		".socks:host":              "''",
		":ignore-hosts":            "['localhost', '127.0.0.0/8', '::1', '*.local']",
		":mode":                    "'manual'",
	}
	return writeGNOMEProxy(values)
}

func sysProxyRestore(snapshot sysProxySnapshot) error {
	var values map[string]string
	if err := json.Unmarshal(snapshot.GNOME, &values); err != nil {
		return fmt.Errorf("чтение резервной копии прокси GNOME: %w", err)
	}
	return writeGNOMEProxy(values)
}

func writeGNOMEProxy(values map[string]string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, key := range gnomeProxyKeys {
		if values[key.id()] == "" {
			return fmt.Errorf("отсутствует настройка прокси GNOME %s", key.id())
		}
		writable, err := key.run(ctx, "writable")
		if err != nil {
			return err
		}
		if writable != "true" {
			return fmt.Errorf("настройка прокси GNOME %s доступна только для чтения", key.id())
		}
	}
	for _, key := range gnomeProxyKeys {
		if _, err := key.run(ctx, "set", values[key.id()]); err != nil {
			return err
		}
	}
	return nil
}

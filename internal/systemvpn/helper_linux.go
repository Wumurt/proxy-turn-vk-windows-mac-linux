package systemvpn

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

const ownershipMarker = "/run/windtt-system-vpn.owned"

// Serve runs the installed privileged companion. PKEXEC_UID identifies the
// caller and the parent PID fixes the only process the helper may attach.
func Serve(ctx context.Context, input io.Reader, output io.Writer) error {
	reply := json.NewEncoder(output)
	session, leaveGroup, err := prepare()
	if err != nil {
		_ = reply.Encode(Reply{Error: err.Error()})
		return err
	}
	defer leaveGroup()
	defer session.stop()
	if err := reply.Encode(Reply{}); err != nil {
		return err
	}

	lines := make(chan []byte)
	scanErr := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(input)
		scanner.Buffer(make([]byte, 4096), MaxRequest)
		for scanner.Scan() {
			select {
			case lines <- append([]byte(nil), scanner.Bytes()...):
			case <-ctx.Done():
				return
			}
		}
		scanErr <- scanner.Err()
	}()
	for {
		select {
		case <-ctx.Done():
			return session.stop()
		case err := <-scanErr:
			return errors.Join(err, session.stop())
		case line := <-lines:
			var request Request
			err := json.Unmarshal(line, &request)
			if err == nil {
				err = session.handle(request)
			}
			result := Reply{}
			if err != nil {
				result.Error = err.Error()
			}
			if err := reply.Encode(result); err != nil {
				return err
			}
		}
	}
}

func (n *network) handle(request Request) error {
	switch request.Action {
	case "protect":
		return n.protect(request.LAN, request.Split)
	case "configure":
		cfg, err := parseConfig(request.Config, request.DNS)
		if err != nil {
			return err
		}
		return n.configure(cfg)
	case "stop":
		return n.stop()
	default:
		return errors.New("неизвестная команда системного VPN")
	}
}

func prepare() (*network, func(), error) {
	pid, err := authorizedParent()
	if err != nil {
		return nil, nil, err
	}
	fd, err := unix.Open("/run/windtt-system-vpn.lock", unix.O_CREAT|unix.O_RDWR|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, nil, err
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = unix.Close(fd)
		return nil, nil, errors.New("системный VPN уже запущен")
	}
	closeLock := true
	defer func() {
		if closeLock {
			_ = unix.Close(fd)
		}
	}()
	for _, path := range []string{ipTool, nftTool} {
		if err := unix.Access(path, unix.X_OK); err != nil {
			return nil, nil, fmt.Errorf("требуется %s: %w", path, err)
		}
	}
	session := &network{
		run:     runCommand,
		claim:   writeOwnershipMarker,
		release: func() error { return os.Remove(ownershipMarker) },
	}
	if data, err := os.ReadFile(ownershipMarker); err == nil {
		state, err := decodeOwnership(data)
		if err != nil {
			cleanup := *session
			cleanup.release = func() error { return nil } // Keep unknown routing data for recovery.
			return nil, nil, errors.Join(fmt.Errorf("чтение состояния маршрутизации: %w", err), cleanup.recover(nil, nil))
		}
		if err := session.recover(state.LAN, state.Split); err != nil {
			return nil, nil, fmt.Errorf("восстановление маршрутов после сбоя: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, nil, err
	}
	if err := unix.Access(wgTool, unix.X_OK); err != nil {
		return nil, nil, fmt.Errorf("требуется %s: %w", wgTool, err)
	}
	if _, err := runCommand(call(resolveTool, "status")); err != nil {
		return nil, nil, fmt.Errorf("системному VPN нужен работающий systemd-resolved: %w", err)
	}
	if err := checkReversePathFilter(); err != nil {
		return nil, nil, err
	}
	leaveGroup, err := enterControlGroup(pid)
	if err != nil {
		return nil, nil, err
	}
	closeLock = false
	return session, func() {
		leaveGroup()
		_ = unix.Close(fd)
	}, nil
}

func authorizedParent() (int, error) {
	uid, err := strconv.ParseUint(os.Getenv("PKEXEC_UID"), 10, 32)
	if os.Geteuid() != 0 || err != nil || uid == 0 {
		return 0, errors.New("запустите системный VPN через установленное приложение и PolicyKit")
	}
	pid := os.Getppid()
	var info unix.Stat_t
	if pid <= 1 || unix.Stat(fmt.Sprintf("/proc/%d", pid), &info) != nil || info.Uid != uint32(uid) {
		return 0, errors.New("не удалось подтвердить владельца процесса WinDTT")
	}
	return pid, nil
}

func ServeApplication(ctx context.Context, input io.Reader, output io.Writer, policy string) (err error) {
	reply := json.NewEncoder(output)
	cleanup, err := prepareApplication(policy)
	if err != nil {
		_ = reply.Encode(Reply{Error: err.Error()})
		return err
	}
	defer func() { err = errors.Join(err, cleanup()) }()
	if err := reply.Encode(Reply{}); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { _, err := io.Copy(io.Discard, input); done <- err }()
	select {
	case <-ctx.Done():
		return nil
	case err := <-done:
		return err
	}
}

func prepareApplication(policy string) (func() error, error) {
	pid, err := authorizedParent()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(ownershipMarker)
	if err != nil {
		return nil, errors.New("сначала подключите WinDTT через --system-vpn --split")
	}
	state, err := decodeOwnership(data)
	if err != nil || state.Split == nil || state.UID != os.Getenv("PKEXEC_UID") {
		return nil, errors.New("для этого пользователя нет активного системного VPN с раздельной маршрутизацией")
	}
	mark := directAppMark
	drop := func() error { return nil }
	switch policy {
	case "direct":
	case "proxy":
		mark = proxyAppMark
		table := fmt.Sprintf("windtt_app_%d", pid)
		// This guard belongs to the application, not the VPN session. If the
		// VPN stops first, the marked app must never fall back to the WAN.
		rules := fmt.Sprintf("create table inet %[1]s\n"+
			"add chain inet %[1]s output { type filter hook output priority filter; policy accept; }\n"+
			"add rule inet %[1]s output meta mark %[2]d oifname \"lo\" accept\n"+
			"add rule inet %[1]s output meta mark %[2]d oifname \"%[3]s\" meta nfproto ipv4 accept\n"+
			"add rule inet %[1]s output meta mark %[2]d reject with icmpx type admin-prohibited\n",
			table, mark, Interface)
		if _, err := runCommand(command{path: nftTool, args: []string{"-f", "-"}, input: rules}); err != nil {
			return nil, err
		}
		drop = func() error {
			_, err := runCommand(call(nftTool, "delete", "table", "inet", table))
			return err
		}
	default:
		return nil, errors.New("приложение может использовать политику proxy или direct")
	}
	leave, err := enterMarkedGroup(pid, mark, true)
	if err != nil {
		return nil, errors.Join(err, drop())
	}
	return func() error {
		leave()
		return drop()
	}, nil
}

type ownership struct {
	LAN   *lanRoute    `json:"lan,omitempty"`
	Split *SplitConfig `json:"split,omitempty"`
	UID   string       `json:"uid,omitempty"`
}

func decodeOwnership(data []byte) (ownership, error) {
	var state ownership
	if len(data) == 0 { // WinDTT 0.3.9
		return state, nil
	}
	var decoded struct {
		ownership
		Prefix netip.Prefix // WinDTT 0.3.10 stored the LAN fields at the top level.
		Device string
		Index  int
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return state, err
	}
	state = decoded.ownership
	if state.LAN == nil && decoded.Prefix.IsValid() {
		state.LAN = &lanRoute{Prefix: decoded.Prefix, Device: decoded.Device, Index: decoded.Index}
	}
	if lan := state.LAN; lan != nil {
		prefix, err := ParseLAN(lan.Prefix.String())
		if err != nil || prefix != lan.Prefix || lan.Device == "" || lan.Index <= 0 {
			return state, errors.New("повреждено сохранённое состояние LAN")
		}
	}
	return state, state.Split.validate()
}

func writeOwnershipMarker(lan *lanRoute, split *SplitConfig) error {
	file, err := os.CreateTemp(filepath.Dir(ownershipMarker), ".windtt-ownership-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(ownership{LAN: lan, Split: split, UID: os.Getenv("PKEXEC_UID")})
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	// Link publishes the complete state without replacing an earlier marker.
	return os.Link(file.Name(), ownershipMarker)
}

// Underlay connections can receive replies from a path different from the one
// chosen for unmarked traffic. Reject strict IPv4 reverse-path filtering
// instead of silently overriding a system administrator's sysctl.
func checkReversePathFilter() error {
	paths, err := filepath.Glob("/proc/sys/net/ipv4/conf/*/rp_filter")
	if err != nil {
		return err
	}
	all, err := os.ReadFile("/proc/sys/net/ipv4/conf/all/rp_filter")
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(all)) == "2" {
		return nil
	}
	for _, path := range paths {
		if filepath.Base(filepath.Dir(path)) == "lo" {
			continue
		}
		value, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		mode := strings.TrimSpace(string(value))
		if mode == "1" || (mode == "0" && strings.TrimSpace(string(all)) == "1") {
			return errors.New("системный VPN несовместим со строгим IPv4 rp_filter; нужен режим loose (2)")
		}
	}
	return nil
}

package systemvpn

import (
	"bufio"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestPartialProtectRollsBackBeforeRemovingFirewall(t *testing.T) {
	var calls []string
	n := &network{run: func(cmd command) ([]byte, error) {
		args := strings.Join(cmd.args, " ")
		calls = append(calls, args)
		if args == "-j list tables" {
			return []byte("{\"nftables\":[]}"), nil
		}
		if strings.HasPrefix(args, "-j") {
			return []byte("[]"), nil
		}
		if strings.HasPrefix(args, "-4 rule add pref "+vpnPref+" ") {
			return nil, errors.New("simulated route failure")
		}
		return nil, nil
	}}
	if err := n.protect("", nil); err == nil || n.guard || len(n.undo) != 0 {
		t.Fatalf("protect result: %v, guarded=%t, undo=%d", err, n.guard, len(n.undo))
	}
	want := []string{
		"-4 rule del pref " + bypassPref + " fwmark " + strconv.Itoa(socketMark) + " lookup main",
		"-4 route del default dev " + Interface + " table " + routeTable + " metric 10",
		"link delete dev " + Interface,
		"delete table inet " + firewall,
	}
	if got := calls[len(calls)-len(want):]; !reflect.DeepEqual(got, want) {
		t.Fatalf("rollback = %v, want %v", got, want)
	}
}

func TestReservedPolicyIsNeverOverwritten(t *testing.T) {
	n := &network{run: func(cmd command) ([]byte, error) {
		switch strings.Join(cmd.args, " ") {
		case "-j link show":
			return []byte("[]"), nil
		case "-j list tables":
			return []byte("{\"nftables\":[]}"), nil
		}
		if cmd.path != ipTool || len(cmd.args) < 4 || cmd.args[3] != "rule" {
			t.Fatalf("unexpected write while checking policy: %s %v", cmd.path, cmd.args)
		}
		return []byte("[{\"priority\":" + vpnPref + "}]"), nil
	}}
	if err := n.protect("", nil); err == nil {
		t.Fatal("policy collision was not detected")
	}
}

func TestStopStillRemovesFirewallIfInterfaceWasRemoved(t *testing.T) {
	var calls []string
	n := &network{
		undo: []command{
			call(nftTool, "delete", "table", "inet", firewall),
			call(ipTool, "link", "delete", "dev", Interface),
		},
		run: func(cmd command) ([]byte, error) {
			calls = append(calls, cmd.path)
			if cmd.path == ipTool {
				return nil, errors.New("Cannot find device")
			}
			return nil, nil
		},
	}
	if err := n.stop(); err != nil || !reflect.DeepEqual(calls, []string{ipTool, nftTool}) {
		t.Fatalf("stop = %v, calls = %v", err, calls)
	}
}

// Run as root under unshare --net. DNS calls are recorded because the
// host's systemd-resolved service belongs to the original namespace.
func TestLinuxKernelFullTunnel(t *testing.T) {
	if os.Getenv("WDTT_TEST_SYSTEM_VPN") != "1" {
		t.Skip("requires root in an isolated Linux network namespace")
	}
	self, err := os.Readlink("/proc/self/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	init, err := os.Readlink("/proc/1/ns/net")
	if err != nil || self == init {
		t.Fatal("refusing to alter networking in the host namespace")
	}
	run := func(path string, args ...string) string {
		t.Helper()
		out, err := runCommand(call(path, args...))
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	run(ipTool, "link", "set", "lo", "up")
	run(ipTool, "link", "add", "underlay0", "type", "veth", "peer", "name", "underlay1")
	run(ipTool, "link", "set", "underlay0", "up")
	run(ipTool, "link", "set", "underlay1", "up")
	run(ipTool, "addr", "add", "192.0.2.2/24", "dev", "underlay0")
	run(ipTool, "route", "add", "default", "via", "192.0.2.1")
	run(ipTool, "-6", "addr", "add", "2001:db8::2/64", "dev", "underlay0", "nodad")
	run(ipTool, "-6", "route", "add", "default", "via", "2001:db8::1")

	leaveGroup, err := enterControlGroup(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	defer leaveGroup()
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	if value, err := unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_MARK); err != nil || value != socketMark {
		t.Fatalf("fresh control socket mark = %#x, %v", value, err)
	}

	var dnsCalls [][]string
	n := &network{run: func(cmd command) ([]byte, error) {
		if cmd.path == resolveTool {
			dnsCalls = append(dnsCalls, cmd.args)
			return nil, nil
		}
		return runCommand(cmd)
	}}
	defer func() {
		if err := n.stop(); err != nil {
			t.Error(err)
		}
	}()
	if err := n.protect("", nil); err != nil {
		t.Fatal(err)
	}
	if got := run(ipTool, "route", "get", "198.51.100.1"); !strings.Contains(got, "dev "+Interface) {
		t.Fatalf("ordinary IPv4 has a physical route before WireGuard is ready: %s", got)
	}
	cfg, err := parseConfig(testConfig(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := n.configure(cfg); err != nil {
		t.Fatal(err)
	}
	if got := run(ipTool, "route", "get", "198.51.100.1"); !strings.Contains(got, "dev "+Interface) {
		t.Fatalf("IPv4 route did not use WireGuard: %s", got)
	}
	if got := run(ipTool, "route", "get", "198.51.100.1", "mark", strconv.Itoa(socketMark)); !strings.Contains(got, "dev underlay0 src 192.0.2.2") {
		t.Fatalf("control socket did not choose the physical source: %s", got)
	}
	if _, err := runCommand(call(ipTool, "-6", "route", "get", "2001:db8:1::1")); err == nil {
		t.Fatal("unmarked IPv6 has a route to the physical network")
	}
	wantDNS := [][]string{{"dns", Interface, "192.0.2.53"}, {"domain", Interface, "~."}, {"default-route", Interface, "yes"}}
	if !reflect.DeepEqual(dnsCalls, wantDNS) {
		t.Fatalf("unexpected DNS configuration: %v", dnsCalls)
	}
	testWireGuardTraffic(t, n)
	if err := n.stop(); err != nil {
		t.Fatal(err)
	}
	if got := run(ipTool, "route", "get", "198.51.100.1"); !strings.Contains(got, "dev underlay0") {
		t.Fatalf("usual IPv4 routing did not return after Stop: %s", got)
	}
	testLANException(t, n, cfg)
	testSplitPolicies(t, n, cfg)
	testMarkedDescendant(t)
	testBootstrapReplies(t, n)
}

// Ubuntu's loose reverse-path filter requires a usable route to the reply's
// source. The remote address deliberately lives outside the directly attached
// subnet, as the VK Teams endpoint does.
func testBootstrapReplies(t *testing.T, n *network) {
	t.Helper()
	pid := newPeerNamespace(t)
	peerIP := func(args ...string) {
		t.Helper()
		if _, err := runCommand(call("/usr/bin/nsenter", append([]string{"-t", pid, "-n", "--", ipTool}, args...)...)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := runCommand(call(ipTool, "link", "set", "underlay1", "netns", pid)); err != nil {
		t.Fatal(err)
	}
	peerIP("link", "set", "underlay1", "up")
	peerIP("link", "set", "lo", "up")
	peerIP("addr", "add", "192.0.2.1/24", "dev", "underlay1")
	peerIP("addr", "add", "198.51.100.1/32", "dev", "lo")
	for path, value := range map[string]string{
		"/proc/sys/net/ipv4/conf/underlay0/rp_filter":      "2\n",
		"/proc/sys/net/ipv4/conf/all/src_valid_mark":       "0\n",
		"/proc/sys/net/ipv4/conf/underlay0/src_valid_mark": "0\n",
	} {
		if err := os.WriteFile(path, []byte(value), 0); err != nil {
			t.Fatal(err)
		}
	}
	address := "198.51.100.1:19841"
	startNamespaceEcho(t, pid, address)
	if err := n.protect("192.0.2.0/24", nil); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := n.stop(); err != nil {
			t.Error(err)
		}
	}()
	dialer := net.Dialer{Timeout: 2 * time.Second, Control: func(_, _ string, raw syscall.RawConn) error {
		var soErr error
		err := raw.Control(func(fd uintptr) { soErr = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_MARK, 0) })
		return errors.Join(err, soErr)
	}}
	if conn, err := dialer.Dial("tcp4", address); err == nil {
		conn.Close()
		t.Fatal("an ordinary app reached the underlay before WireGuard was ready")
	}
	control, err := net.DialTimeout("tcp4", address, 2*time.Second)
	if err != nil {
		t.Fatalf("marked control connection lost the reply before WireGuard was ready: %v", err)
	}
	defer control.Close()
	_ = control.SetDeadline(time.Now().Add(time.Second))
	if _, err := io.WriteString(control, "ok"); err != nil {
		t.Fatal(err)
	}
	body := make([]byte, 2)
	if _, err := io.ReadFull(control, body); err != nil || string(body) != "ok" {
		t.Fatalf("underlay TCP response = %q, %v", body, err)
	}
}

func testMarkedDescendant(t *testing.T) {
	t.Helper()
	in, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer write.Close()
	out, result, err := os.Pipe()
	if err != nil {
		in.Close()
		t.Fatal(err)
	}
	defer out.Close()
	command := exec.Command("/usr/bin/bash", "-c", `read -r _; "$1" -test.run='^TestMarkedAppWorker$' <&0 &`, "bash", os.Args[0])
	command.Stdin, command.Stdout, command.Stderr = in, result, os.Stderr
	command.Env = append(os.Environ(), "WDTT_TEST_APP_WORKER=1")
	if err := command.Start(); err != nil {
		in.Close()
		result.Close()
		t.Fatal(err)
	}
	in.Close()
	result.Close()
	leave, err := enterMarkedGroup(command.Process.Pid, proxyAppMark, true)
	if err != nil {
		_ = command.Process.Kill()
		_ = command.Wait()
		t.Fatal(err)
	}
	if _, err := io.WriteString(write, "start\n"); err != nil {
		t.Fatal(err)
	}
	if err := command.Wait(); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(out)
	if ready, err := reader.ReadString('\n'); err != nil || ready != "ready\n" {
		t.Fatalf("app descendant: %q, %v", ready, err)
	}
	drained := make(chan struct{})
	go func() { leave(); close(drained) }()
	select {
	case <-drained:
		t.Fatal("cgroup torn down while the app descendant was still alive")
	case <-time.After(200 * time.Millisecond):
	}
	if _, err := io.WriteString(write, "connect\n"); err != nil {
		t.Fatal(err)
	}
	if mark, err := reader.ReadString('\n'); err != nil || mark != strconv.Itoa(proxyAppMark)+"\n" {
		t.Fatalf("socket opened by surviving app has mark %q, %v", mark, err)
	}
	select {
	case <-drained:
	case <-time.After(4 * time.Second):
		t.Fatal("exited app group was not released")
	}
}

func TestMarkedAppWorker(t *testing.T) {
	if os.Getenv("WDTT_TEST_APP_WORKER") != "1" {
		t.Skip("used by the isolated kernel test")
	}
	fmt.Println("ready")
	if _, err := bufio.NewReader(os.Stdin).ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	mark, err := unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_MARK)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println(mark)
}

func testSplitPolicies(t *testing.T, n *network, cfg config) {
	t.Helper()
	limited := netip.MustParsePrefix("198.51.100.1/32")
	other := "203.0.113.1"
	tunnelMark := strconv.Itoa(proxyAppMark)
	excludedMark := strconv.Itoa(directAppMark)
	route := func(addr, mark, want string) {
		t.Helper()
		args := []string{"-4", "route", "get", addr}
		if mark != "" {
			args = append(args, "mark", mark)
		}
		out, err := runCommand(call(ipTool, args...))
		if err != nil || !strings.Contains(string(out), "dev "+want) {
			t.Fatalf("route to %s mark %s = %s, %v; wanted %s", addr, mark, out, err, want)
		}
	}
	for _, mode := range []struct {
		policy, exception, defaultDevice, exceptionDevice string
	}{
		{"proxy", "direct", Interface, "underlay0"},
		{"direct", "proxy", "underlay0", Interface},
	} {
		split := &SplitConfig{Default: mode.policy, Rules: []SplitRule{{Prefix: limited, Policy: mode.exception}}}
		if err := n.protect("", split); err != nil {
			t.Fatal(err)
		}
		if err := n.configure(cfg); err != nil {
			t.Fatal(err)
		}
		route(other, "", mode.defaultDevice)
		route(limited.Addr().String(), "", mode.exceptionDevice)
		route(other, tunnelMark, Interface)
		route(other, excludedMark, "underlay0")
		rules, err := runCommand(call(nftTool, "list", "table", "inet", firewall))
		if err != nil || !strings.Contains(string(rules), "ip daddr "+limited.Addr().String()) {
			t.Fatalf("split rule absent from firewall: %s, %v", rules, err)
		}
		if err := n.stop(); err != nil {
			t.Fatal(err)
		}
		route(other, "", "underlay0")
	}
}

func testLANException(t *testing.T, n *network, cfg config) {
	t.Helper()
	if err := n.protect("192.0.2.0/24", nil); err != nil {
		t.Fatal(err)
	}
	for _, configured := range []bool{false, true} {
		if configured {
			if err := n.configure(cfg); err != nil {
				t.Fatal(err)
			}
		}
		lan, err := runCommand(call(ipTool, "route", "get", "192.0.2.20"))
		if err != nil || !strings.Contains(string(lan), "dev underlay0") || strings.Contains(string(lan), " via ") {
			t.Fatalf("LAN must be on-link while VPN configured=%t: %s, %v", configured, lan, err)
		}
		outside, err := runCommand(call(ipTool, "route", "get", "198.51.100.1"))
		if err != nil || !strings.Contains(string(outside), "dev "+Interface) {
			t.Fatalf("external IPv4 before or after WireGuard configuration = %s, %v", outside, err)
		}
	}
	rules, err := runCommand(call(nftTool, "list", "table", "inet", firewall))
	if err != nil || !strings.Contains(string(rules), "ip daddr 192.0.2.0/24 oif") {
		t.Fatalf("LAN firewall exception missing: %s, %v", rules, err)
	}
	if err := n.stop(); err != nil {
		t.Fatal(err)
	}
	rules, err = runCommand(call(ipTool, "-4", "rule", "show"))
	if err != nil || strings.Contains(string(rules), lanPref+":") {
		t.Fatalf("LAN exception survived Stop: %s, %v", rules, err)
	}
}

const echoAddress = "10.82.0.1:19841"

func newPeerNamespace(t *testing.T) string {
	t.Helper()
	control := exec.Command("/usr/bin/unshare", "--net", "--", "/usr/bin/sleep", "60")
	if err := control.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = control.Process.Kill(); _ = control.Wait() })
	pid := strconv.Itoa(control.Process.Pid)
	self, _ := os.Readlink("/proc/self/ns/net")
	for attempt := 0; ; attempt++ {
		peer, err := os.Readlink("/proc/" + pid + "/ns/net")
		if err == nil && peer != self {
			break
		}
		if attempt == 50 {
			t.Fatal("peer network namespace did not start")
		}
		time.Sleep(20 * time.Millisecond)
	}
	return pid
}

func testWireGuardTraffic(t *testing.T, n *network) {
	t.Helper()
	pid := newPeerNamespace(t)
	run := func(spec command) {
		t.Helper()
		if _, err := runCommand(spec); err != nil {
			t.Fatal(err)
		}
	}
	runPeer := func(path string, args ...string) {
		t.Helper()
		run(call("/usr/bin/nsenter", append([]string{"-t", pid, "-n", "--", path}, args...)...))
	}
	keys := func() (string, string) {
		t.Helper()
		private, err := ecdh.X25519().GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return base64.StdEncoding.EncodeToString(private.Bytes()), base64.StdEncoding.EncodeToString(private.PublicKey().Bytes())
	}
	serverPrivate, serverPublic := keys()
	clientPrivate, clientPublic := keys()
	run(call(ipTool, "link", "add", "wdtt-peer", "type", "wireguard"))
	run(call(ipTool, "link", "set", "wdtt-peer", "netns", pid))
	// WireGuard retains its UDP socket in the namespace where the interface
	// was created. Its peer IP lives in the second namespace.
	runPeer(ipTool, "addr", "add", "10.82.0.1/32", "dev", "wdtt-peer")
	server := "[Interface]\nListenPort=9000\nPrivateKey=" + serverPrivate + "\n[Peer]\nPublicKey=" + clientPublic + "\nAllowedIPs=10.82.0.2/32\n"
	run(command{path: "/usr/bin/nsenter", args: []string{"-t", pid, "-n", "--", wgTool, "setconf", "wdtt-peer", "/dev/stdin"}, input: server})
	runPeer(ipTool, "link", "set", "wdtt-peer", "up")
	runPeer(ipTool, "route", "add", "10.82.0.2/32", "dev", "wdtt-peer")
	cfg, err := parseConfig(testConfig(), nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg.wg = "[Interface]\nPrivateKey=" + clientPrivate + "\n[Peer]\nPublicKey=" + serverPublic + "\nAllowedIPs=0.0.0.0/0\nEndpoint=127.0.0.1:9000\n"
	if err := n.configure(cfg); err != nil {
		t.Fatal(err)
	}

	startNamespaceEcho(t, pid, echoAddress)
	dialer := net.Dialer{
		Timeout: 5 * time.Second,
		Control: func(_, _ string, raw syscall.RawConn) error {
			// This socket stands in for an ordinary app outside WinDTT's cgroup.
			var sockErr error
			err := raw.Control(func(fd uintptr) { sockErr = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_MARK, 0) })
			return errors.Join(err, sockErr)
		},
	}
	for _, protocol := range []string{"tcp4", "udp4"} {
		conn, err := dialer.Dial(protocol, echoAddress)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		if _, err := io.WriteString(conn, protocol); err != nil {
			t.Fatal(err)
		}
		response := make([]byte, len(protocol))
		if _, err := io.ReadFull(conn, response); err != nil || string(response) != protocol {
			t.Fatalf("%s through WireGuard: %q, %v", protocol, response, err)
		}
	}
}

func startNamespaceEcho(t *testing.T, pid, address string) {
	t.Helper()
	echo := exec.Command("/usr/bin/nsenter", "-t", pid, "-n", "--", os.Args[0], "-test.run=^TestIsolatedWireGuardPeer$")
	echo.Env = append(os.Environ(), "WDTT_TEST_VPN_PEER="+address)
	echo.Stderr = os.Stderr
	stdout, err := echo.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := echo.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = echo.Process.Kill(); _ = echo.Wait() })
	ready := make(chan string, 1)
	go func() { line, _ := bufio.NewReader(stdout).ReadString('\n'); ready <- line }()
	select {
	case line := <-ready:
		if line != "ready\n" {
			t.Fatalf("peer startup: %s", line)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("peer did not start")
	}
}

func TestIsolatedWireGuardPeer(t *testing.T) {
	address := os.Getenv("WDTT_TEST_VPN_PEER")
	if address == "" {
		t.Skip("used by the isolated kernel test")
	}
	tcp, err := net.Listen("tcp4", address)
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	udp, err := net.ListenPacket("udp4", address)
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	go func() {
		conn, err := tcp.Accept()
		if err == nil {
			defer conn.Close()
			_, _ = io.Copy(conn, conn)
		}
	}()
	fmt.Println("ready")
	buf := make([]byte, 32)
	count, addr, err := udp.ReadFrom(buf)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := udp.WriteTo(buf[:count], addr); err != nil {
		t.Fatal(err)
	}
}

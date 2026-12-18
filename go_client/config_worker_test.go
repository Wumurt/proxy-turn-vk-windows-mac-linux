package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/dtls/v3"
	"github.com/pion/dtls/v3/pkg/crypto/selfsign"
	"github.com/pion/turn/v5"
)

func TestConfigRequestedByConnectedWorker(t *testing.T) {
	checkConfigThroughTURN(t, turnWorkerTest{ids: []int{1, 2}, ready: 1})
}

func TestWorkerRetriesOnAnotherTURNRelay(t *testing.T) {
	checkConfigThroughTURN(t, turnWorkerTest{ids: []int{1}, ready: 1})
}

func TestSilentTURNWorkerTakesWorkingRelayBeforeFullTimeout(t *testing.T) {
	checkConfigThroughTURN(t, turnWorkerTest{ids: []int{1, 2}, ready: 2, silent: true})
}

func TestNewWorkerStartsOnWorkingRelay(t *testing.T) {
	checkConfigThroughTURN(t, turnWorkerTest{ids: []int{2, 4, 6, 8, 10, 12, 14, 16, 1}, ready: 9, preferWorking: true})
}

type turnWorkerTest struct {
	ids           []int
	ready         int
	silent        bool
	preferWorking bool
}

// A peer that receives nothing produces a real DTLS handshake timeout.
type silentTestRelay struct {
	*turn.RelayAddressGeneratorStatic
}

func (r silentTestRelay) AllocatePacketConn(config turn.AllocateListenerConfig) (net.PacketConn, net.Addr, error) {
	conn, addr, err := r.RelayAddressGeneratorStatic.AllocatePacketConn(config)
	return silentTestPacketConn{conn}, addr, err
}

type silentTestPacketConn struct{ net.PacketConn }

func (silentTestPacketConn) WriteTo(p []byte, _ net.Addr) (int, error) { return len(p), nil }

func checkConfigThroughTURN(t *testing.T, test turnWorkerTest) {
	t.Helper()
	const groupID = 1741
	const realm, password = "test", "turn-password"
	const config = "[Interface]\nAddress = 10.77.0.2/32"
	now := time.Now()
	user := fmt.Sprintf("%d:test", now.Add(8*time.Hour).Unix())
	var blockedRequests atomic.Int32
	startRelay := func(allow bool) string {
		t.Helper()
		socket, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = socket.Close() })
		generator := &turn.RelayAddressGeneratorStatic{
			RelayAddress: net.IPv4(127, 0, 0, 1),
			Address:      "127.0.0.1",
		}
		var relayGenerator turn.RelayAddressGenerator = generator
		if !allow && test.silent {
			relayGenerator = silentTestRelay{generator}
		}
		server, err := turn.NewServer(turn.ServerConfig{
			Realm: realm,
			AuthHandler: func(ra *turn.RequestAttributes) (string, []byte, bool) {
				if !allow {
					blockedRequests.Add(1)
				}
				return user, turn.GenerateAuthKey(user, realm, password), ra.Username == user
			},
			PacketConnConfigs: []turn.PacketConnConfig{{
				PacketConn:            socket,
				RelayAddressGenerator: relayGenerator,
				PermissionHandler:     func(net.Addr, net.IP) bool { return allow || test.silent },
			}},
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = server.Close() })
		return socket.LocalAddr().String()
	}

	goodRelay, blockedRelay := startRelay(true), startRelay(false)
	reply := fmt.Sprintf(`{"turn_server":{"urls":["turn:%s","turn:%s"],"username":%q,"credential":%q}}`,
		goodRelay, blockedRelay, user, password)
	withFakeSource(t, fakeTeams(t, now, reply))
	oldMode := getVkAuthMode()
	setVkAuthMode(vkAuthModeTeams)
	t.Cleanup(func() { setVkAuthMode(oldMode) })
	t.Cleanup(func() {
		credentialsStore.mu.Lock()
		delete(credentialsStore.caches, getCacheID(groupID*100))
		credentialsStore.mu.Unlock()
	})

	cert, err := selfsign.GenerateSelfSigned()
	if err != nil {
		t.Fatal(err)
	}
	server, err := dtls.Listen("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)}, &dtls.Config{
		Certificates:         []tls.Certificate{cert},
		ExtendedMasterSecret: dtls.RequireExtendedMasterSecret,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	request := make(chan string, test.ready)
	go func() {
		for i := 0; i < test.ready; i++ {
			conn, err := server.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
				buf := make([]byte, 1024)
				if n, err := conn.Read(buf); err == nil {
					command, _, _ := strings.Cut(string(buf[:n]), ":")
					request <- command
					if command == "GETCONF" {
						_, _ = conn.Write([]byte(config))
					}
					if test.ready > 1 {
						<-ctx.Done()
					}
				}
			}()
		}
	}()

	stats := NewStats()
	dispatcher := NewDispatcherPendingTUN(ctx, stats)
	defer dispatcher.Shutdown()
	configCh := make(chan string, 1)
	done := make(chan struct{})
	var paused int32
	go func() {
		defer close(done)
		// Worker 1 starts on the blocked relay. Worker 2 starts on the working relay.
		WorkerGroup(ctx, groupID, 0, &TurnParams{Hashes: []string{teamsLinkPlaceholder}}, server.Addr().(*net.UDPAddr),
			dispatcher, "9000", true, configCh, test.ids, &paused, "test-device", "test-secret", stats, nil, nil)
	}()
	defer func() { cancel(); <-done }()
	select {
	case got := <-request:
		if got != "GETCONF" {
			t.Fatalf("connected worker sent %q before the tunnel had a config", got)
		}
	case <-ctx.Done():
		t.Fatal("connected worker did not contact the server")
	}
	select {
	case got := <-configCh:
		if got != config {
			t.Fatalf("config = %q, want %q", got, config)
		}
	case <-ctx.Done():
		t.Fatal("connected worker did not deliver the config")
	}
	for i := 1; i < test.ready; i++ {
		select {
		case <-request:
		case <-ctx.Done():
			t.Fatalf("only %d of %d workers reached the server before the deadline", i, test.ready)
		}
	}
	if test.preferWorking && blockedRequests.Load() != 0 {
		t.Fatal("late worker tried the blocked relay although a working relay was already active")
	}
}

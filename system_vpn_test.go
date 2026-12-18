package main

import (
	"errors"
	"reflect"
	"testing"

	"wdtt/internal/systemvpn"
)

func TestSystemVPNLANOptions(t *testing.T) {
	for _, args := range [][]string{
		{"--system-vpn", "--lan=192.168.1.23/24"},
		{"--lan=192.168.1.0/24", "--system-vpn"},
	} {
		enabled, lan, _, err := systemVPNOptions(args)
		if err != nil || !enabled || lan != "192.168.1.0/24" {
			t.Fatalf("options %v: mode=%t lan=%q err=%v", args, enabled, lan, err)
		}
	}
	if _, _, _, err := systemVPNOptions([]string{"--lan=192.168.1.0/24"}); err == nil {
		t.Fatal("accepted LAN outside system VPN mode")
	}
}

func TestSystemVPNOpensHelperAtConnectAndAllowsRetry(t *testing.T) {
	session := newSystemVPN("", true)
	denied := errors.New("authorization canceled")
	var opens, closes int
	var requests []string
	session.open = func() (*systemVPN, error) {
		opens++
		if opens == 1 {
			return nil, denied
		}
		return &systemVPN{
			send: func(request systemvpn.Request) error {
				requests = append(requests, request.Action)
				return nil
			},
			close: func() error { closes++; return nil },
		}, nil
	}
	if err := session.stop(); err != nil || opens != 0 {
		t.Fatalf("stop opened the helper: opens=%d, err=%v", opens, err)
	}
	if _, err := session.protect(1); !errors.Is(err, denied) || session.needsCleanup() {
		t.Fatalf("authorization failure activated the guard: %v", err)
	}
	if created, err := session.protect(1); err != nil || !created {
		t.Fatalf("retry failed: %t, %v", created, err)
	}
	if created, err := session.protect(2); err != nil || created {
		t.Fatalf("engine restart recreated the guard: %t, %v", created, err)
	}
	if err := session.stop(); err != nil {
		t.Fatal(err)
	}
	if created, err := session.protect(3); err != nil || !created {
		t.Fatalf("connect after Stop failed: %t, %v", created, err)
	}
	if err := session.closeSession(); err != nil {
		t.Fatal(err)
	}
	if err := session.closeSession(); err != nil {
		t.Fatal(err)
	}
	if _, err := session.protect(4); err == nil {
		t.Fatal("a closed VPN session reopened")
	}
	if opens != 2 || closes != 1 || !reflect.DeepEqual(requests, []string{"protect", "stop", "protect"}) {
		t.Fatalf("helper opens=%d, closes=%d, requests=%v", opens, closes, requests)
	}
}

func TestSystemVPNProtectsAcrossEngineGenerations(t *testing.T) {
	var requests []string
	session := &systemVPN{lan: "192.168.1.0/24", send: func(request systemvpn.Request) error {
		requests = append(requests, request.Action)
		if request.Action == "protect" && request.LAN != "192.168.1.0/24" {
			t.Fatalf("protect request did not forward LAN: %+v", request)
		}
		return nil
	}}
	if created, err := session.protect(1); err != nil || !created {
		t.Fatalf("protect initial: %t, %v", created, err)
	}
	session.invalidate()
	if err := session.configure(1, "...", nil); !errors.Is(err, errWGTunnelStale) {
		t.Fatalf("accepted obsolete config: %v", err)
	}
	if created, err := session.protect(2); err != nil || created {
		t.Fatalf("recreated protection on restart: %t, %v", created, err)
	}
	if err := session.configure(2, "...", nil); err != nil {
		t.Fatal(err)
	}
	if err := session.stop(); err != nil {
		t.Fatal(err)
	}
	if err := session.configure(2, "...", nil); !errors.Is(err, errWGTunnelStale) {
		t.Fatalf("accepted config after stop: %v", err)
	}
	if !reflect.DeepEqual(requests, []string{"protect", "configure", "stop"}) {
		t.Fatalf("messages: %v", requests)
	}
}

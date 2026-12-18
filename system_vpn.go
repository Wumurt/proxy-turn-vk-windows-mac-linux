package main

import (
	"errors"
	"flag"
	"net/netip"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"wdtt/internal/systemvpn"
)

func systemVPNOptions(args []string) (bool, string, bool, error) {
	for _, arg := range args {
		name, _, _ := strings.Cut(arg, "=")
		if name == "--system-vpn" || name == "--lan" || name == "--split" {
			options := flag.NewFlagSet("windtt", flag.ContinueOnError)
			enabled := options.Bool("system-vpn", false, "системный VPN")
			lan := options.String("lan", "", "IPv4-подсеть LAN, доступная напрямую")
			split := options.Bool("split", false, "применять вкладку «Маршрутизация» к системному VPN")
			if err := options.Parse(args); err != nil {
				return false, "", false, err
			}
			if options.NArg() != 0 || ((*lan != "" || *split) && !*enabled) {
				return false, "", false, errors.New("использование: windtt --system-vpn [--split] [--lan=192.168.1.0/24]")
			}
			if *lan != "" {
				prefix, err := systemvpn.ParseLAN(*lan)
				if err != nil {
					return false, "", false, err
				}
				return *enabled, prefix.String(), *split, nil
			}
			return *enabled, "", *split, nil
		}
	}
	return false, "", false, nil
}

type systemVPN struct {
	mu            sync.Mutex
	open          func() (*systemVPN, error)
	send          func(systemvpn.Request) error
	close         func() error
	closed        bool
	gen           uint64
	lan           string
	useSplit      bool
	split         *systemvpn.SplitConfig
	protected     bool
	cleanupNeeded bool
}

func newSystemVPN(lan string, split bool) *systemVPN {
	return &systemVPN{
		open:     func() (*systemVPN, error) { return openSystemVPN() },
		lan:      lan,
		useSplit: split,
	}
}

func (v *systemVPN) protect(gen uint64) (bool, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return false, errors.New("системный VPN закрыт")
	}
	if v.send == nil {
		helper, err := v.open()
		if err != nil {
			return false, err
		}
		v.send, v.close = helper.send, helper.close
	}
	created := !v.protected
	if created {
		if err := v.send(systemvpn.Request{Action: "protect", LAN: v.lan, Split: v.split}); err != nil {
			v.cleanupNeeded = true
			return false, err
		}
		v.protected = true
	}
	v.gen = gen
	return created, nil
}

func (v *systemVPN) needsCleanup() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.protected || v.cleanupNeeded
}

func (v *systemVPN) closeSession() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return nil
	}
	v.closed, v.gen = true, 0
	if v.close != nil {
		return v.close()
	}
	return nil
}

func (v *systemVPN) configure(gen uint64, conf string, dns []netip.Addr) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.protected || gen != v.gen {
		return errWGTunnelStale
	}
	override := make([]string, 0, len(dns))
	for _, addr := range dns {
		override = append(override, addr.String())
	}
	return v.send(systemvpn.Request{Action: "configure", Config: conf, DNS: override})
}

func (v *systemVPN) invalidate() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.gen = 0
}

func (v *systemVPN) stop() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.gen = 0
	if !v.protected && !v.cleanupNeeded {
		return nil
	}
	if err := v.send(systemvpn.Request{Action: "stop"}); err != nil {
		return err
	}
	v.protected = false
	v.cleanupNeeded = false
	return nil
}

func (a *App) SystemVPNMode() bool { return a.systemVPN != nil }

func (a *App) SystemVPNSplit() bool { return a.systemVPN != nil && a.systemVPN.useSplit }

func (v *systemVPN) updateSplit(split *systemvpn.SplitConfig) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.protected {
		v.split = split
	}
}

func (a *App) SystemVPNLAN() string {
	if a.systemVPN == nil {
		return ""
	}
	return a.systemVPN.lan
}

func (a *App) configureSystemVPN(conf string, dns []netip.Addr, gen uint64) {
	err := a.systemVPN.configure(gen, conf, dns)
	if errors.Is(err, errWGTunnelStale) {
		return
	}
	a.withTunnelGen(gen, func() {
		status := "active"
		if err != nil {
			status = "error"
			a.log("Системный VPN: "+err.Error(), "error")
		} else if a.SystemVPNSplit() {
			a.log("Системный VPN настроен: применяются правила маршрутизации.", "success")
		} else {
			a.log("Системный VPN настроен: IPv4 и DNS через WireGuard.", "success")
		}
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "systemvpn:status", status)
		}
	})
}

func (a *App) stopSystemVPN() error {
	if a.systemVPN == nil {
		return nil
	}
	a.tunnelMu.Lock()
	defer a.tunnelMu.Unlock()
	if a.tunnelRunning || !a.stopRequested {
		return errors.New("движок ещё останавливается")
	}
	return a.systemVPN.stop()
}

//go:build linux && cgo

package main

/*
#cgo pkg-config: ayatana-appindicator3-0.1
#include <stdlib.h>

void wdtt_tray_init(const char *icon);
void wdtt_tray_update(const char *status);
void wdtt_tray_remove(void);
*/
import "C"

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"unsafe"
)

var linuxTrayApp atomic.Pointer[App]
var linuxTrayConnected atomic.Bool

func trayInit(a *App) {
	icon := filepath.Join(a.baseDir, "windtt.png")
	if err := os.WriteFile(icon, appIcon, 0o600); err != nil {
		a.log("Системный трей: "+err.Error(), "warn")
		return
	}
	linuxTrayApp.Store(a)
	path := C.CString(icon)
	C.wdtt_tray_init(path)
	C.free(unsafe.Pointer(path))
}

func trayRemove(a *App) {
	if linuxTrayApp.CompareAndSwap(a, nil) {
		linuxTrayConnected.Store(false)
		C.wdtt_tray_remove()
	}
}

func trayUpdateStatus(a *App) {
	if linuxTrayApp.Load() != a {
		return
	}
	status := C.CString(a.trayStatusText())
	C.wdtt_tray_update(status)
	C.free(unsafe.Pointer(status))
}

func trayActivateApp() {}
func trayGetApp() *App { return linuxTrayApp.Load() }
func trayAvailable() bool {
	return linuxTrayApp.Load() != nil && linuxTrayConnected.Load()
}

//export wdttTrayConnected
func wdttTrayConnected(connected C.int) {
	previous := linuxTrayConnected.Swap(connected != 0)
	if previous && connected == 0 {
		if app := trayGetApp(); app != nil && !app.windowVisible.Load() {
			go app.showWindowFromTray()
		}
	}
}

//export wdttTrayShow
func wdttTrayShow() { go trayShowAction() }

//export wdttTrayQuit
func wdttTrayQuit() { go trayQuitAction() }

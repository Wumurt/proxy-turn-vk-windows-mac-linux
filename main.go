package main

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed frontend
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

// Сборка создаёт wdtt-client.exe из go_client/ перед встраиванием бинарника.
//
//go:embed wdtt-client.exe
var clientExeData []byte

// Сборка создаёт wdtt-server из server_src/ для VPS на Linux amd64.
//
//go:embed assets/server/wdtt-server
var serverBinaryData []byte

// deploy.sh — установочный скрипт для VPS, зеркалируется из upstream
// через sync.yml. Раньше качался с raw.githubusercontent.com на каждый
// клик Deploy/Удалить — теперь встроен, деплой не зависит от сети в моменте.
//
//go:embed assets/deploy.sh
var deployScriptData []byte

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() (err error) {
	if len(os.Args) > 1 {
		if policy, ok := strings.CutPrefix(os.Args[1], "--app-route="); ok {
			if len(os.Args) < 4 || os.Args[2] != "--" {
				return errors.New("использование: windtt --app-route=proxy|direct -- программа [аргументы]")
			}
			return runSplitApplication(policy, os.Args[3:])
		}
	}
	fullVPN, lan, split, err := systemVPNOptions(os.Args[1:])
	if err != nil {
		return err
	}
	unlock, err := lockAppInstance()
	if err != nil {
		return err
	}
	defer unlock()

	tmpExe, err := extractClientExe(clientExeData)
	if err == nil {
		defer os.RemoveAll(filepath.Dir(tmpExe))
	}

	app := NewAppWithExe(tmpExe)
	if fullVPN {
		if runtime.GOOS != "linux" {
			return errors.New("режим системного VPN доступен на Linux")
		}
		app.systemVPN = newSystemVPN(lan, split)
		defer func() { err = errors.Join(err, app.systemVPN.closeSession()) }()
	}
	app.serverBinary = serverBinaryData
	app.deployScript = deployScriptData

	// GPU-ускорение WebView2 применяется при следующем запуске (WebView2
	// фиксирует флаг при создании окна). Приоритет: конфиг (disable_gpu) →
	// env WDTT_DISABLE_GPU → дефолт (ускорение включено).
	gpuDisabled, gpuSet := gpuDisabledFromConfig()
	if !gpuSet {
		gpuDisabled = os.Getenv("WDTT_DISABLE_GPU") == "1"
	}

	return wails.Run(&options.App{
		Title:     "WinDTT  v" + AppVersion,
		Width:     1050,
		Height:    720,
		MinWidth:  980,
		MinHeight: 600,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 11, G: 18, B: 32, A: 255},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		OnBeforeClose:    app.beforeClose,
		Bind: []interface{}{
			app,
		},
		Linux: &linux.Options{
			Icon:             appIcon,
			ProgramName:      "windtt",
			WebviewGpuPolicy: linux.WebviewGpuPolicyNever,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			DisableWindowIcon:    false,
			WebviewGpuIsDisabled: gpuDisabled,
			Theme:                windows.SystemDefault,
		},
	})
}

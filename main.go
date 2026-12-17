package main

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"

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

// wdtt-client.exe вшивается при сборке через go:embed.
// В репо лежит 64-байтная MZ-заглушка; CI перезаписывает её
// настоящим бинарником перед wails build.
//
//go:embed wdtt-client.exe
var clientExeData []byte

// wdtt-server — серверный бинарник Linux amd64.
// В репо лежит ELF-заглушка; CI собирает настоящий из server_src/.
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

func run() error {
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

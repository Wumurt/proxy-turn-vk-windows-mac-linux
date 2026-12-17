//go:build linux && cgo && production

package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func TestLinuxWebViewBridge(t *testing.T) {
	if os.Getenv("WDTT_TEST_GTK") != "1" {
		t.Skip("requires a GTK desktop session or Xvfb")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		switch r.URL.Path {
		case "/success":
			fmt.Fprint(w, `<script>window.webkit.messageHandlers.wdttTestSuccess.postMessage("synthetic-token")</script>`)
		case "/failure":
			fmt.Fprint(w, `<script>window.webkit.messageHandlers.wdttTestFailure.postMessage("synthetic-error")</script>`)
		case "/invalid":
			fmt.Fprint(w, `<script>window.webkit.messageHandlers.wdttTestSuccess.postMessage("token\ninvalid")</script>`)
		default:
			fmt.Fprint(w, "<p>Pending</p>")
		}
	}))
	defer server.Close()

	results := make(chan [4]string, 1)
	err := wails.Run(&options.App{
		Title:       "WinDTT Linux integration test",
		AssetServer: &assetserver.Options{Assets: assets},
		Linux:       &linux.Options{WebviewGpuPolicy: linux.WebviewGpuPolicyNever},
		OnStartup: func(ctx context.Context) {
			results <- [4]string{
				runLinuxWebView("Success", server.URL+"/success", "", "wdttTestSuccess", "wdttTestFailure", 300, 240, 15, true),
				runLinuxWebView("Failure", server.URL+"/failure", "", "wdttTestSuccess", "wdttTestFailure", 300, 240, 15, false),
				runLinuxWebView("Invalid", server.URL+"/invalid", "", "wdttTestSuccess", "wdttTestFailure", 300, 240, 15, false),
				runLinuxWebView("Timeout", server.URL+"/timeout", "", "wdttTestSuccess", "wdttTestFailure", 300, 240, 1, false),
			}
			runtime.Quit(ctx)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-results:
		want := [4]string{"synthetic-token", "error:synthetic-error", "error:некорректный ответ", "error:время ожидания истекло"}
		if got != want {
			t.Fatalf("WebKitGTK results = %q, want %q", got, want)
		}
	default:
		t.Fatal("GTK exited before sending the dialog results")
	}
}

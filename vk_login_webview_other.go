//go:build !windows && !darwin && (!linux || !cgo)

package main

import "errors"

func openVkLoginWebView(baseDir string, _ bool) (string, error) {
	return "", errors.New("VK login requires a native webview")
}

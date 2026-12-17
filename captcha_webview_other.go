//go:build !windows && !darwin && (!linux || !cgo)

package main

func openCaptchaWebView(redirectURI string, baseDir string, _ bool, onResult func(result string)) {
	onResult("error:webview captcha не поддерживается на этой ОС")
}

//go:build linux && cgo

package main

/*
#cgo pkg-config: gtk+-3.0 webkit2gtk-4.1
#include <glib.h>
#include <stdlib.h>

char *wdtt_dialog(const char *title, const char *uri, const char *script,
                  const char *success, const char *failure, int width, int height,
                  unsigned int timeout, gboolean direct);
*/
import "C"

import (
	"errors"
	"net/url"
	"strings"
	"unsafe"
)

const vkDialogTimeoutSeconds = 600

func openVkLoginWebView(_ string, direct bool) (string, error) {
	result := runLinuxWebView("WinDTT — вход в VK", "https://m.vk.ru/login",
		vkLoginBridgeShimJS+vkLoginJS, "wdttVkToken", "wdttVkError", 480, 720, vkDialogTimeoutSeconds, direct)
	if detail, failed := strings.CutPrefix(result, "error:"); failed {
		return "", errors.New(detail)
	}
	return result, nil
}

func openCaptchaWebView(redirectURI, _ string, direct bool, onResult func(string)) {
	u, err := url.Parse(redirectURI)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		onResult("error:некорректный адрес капчи VK")
		return
	}
	result := runLinuxWebView("WinDTT — подтверждение (капча VK)", redirectURI,
		captchaBridgeShimJS+captchaInterceptorJS, "wdttCaptchaSuccess", "wdttCaptchaError",
		420, 640, vkDialogTimeoutSeconds, direct)
	onResult(result)
}

func runLinuxWebView(title, uri, script, success, failure string, width, height, timeoutSeconds int, direct bool) string {
	cTitle, cURI, cScript := C.CString(title), C.CString(uri), C.CString(script)
	cSuccess, cFailure := C.CString(success), C.CString(failure)
	defer C.free(unsafe.Pointer(cTitle))
	defer C.free(unsafe.Pointer(cURI))
	defer C.free(unsafe.Pointer(cScript))
	defer C.free(unsafe.Pointer(cSuccess))
	defer C.free(unsafe.Pointer(cFailure))

	var noProxy C.gboolean
	if direct {
		noProxy = 1
	}
	value := C.wdtt_dialog(cTitle, cURI, cScript, cSuccess, cFailure, C.int(width), C.int(height), C.uint(timeoutSeconds), noProxy)
	defer C.g_free(C.gpointer(value))
	return C.GoString(value)
}

//go:build !linux

package main

import "errors"

func openSystemVPN(_ ...string) (*systemVPN, error) {
	return nil, errors.New("режим системного VPN доступен на Linux")
}

func runSplitApplication(string, []string) error {
	return errors.New("системная маршрутизация приложений доступна на Linux")
}

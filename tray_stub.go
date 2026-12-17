//go:build !windows && !darwin && (!linux || !cgo)

package main

// На платформах без реализации системного трея все функции — no-op.
// Интерфейс сохранён, чтобы app.go собирался на любой ОС.

func trayInit(a *App)         {}
func trayRemove(a *App)       {}
func trayUpdateStatus(a *App) {}
func trayActivateApp()        {}
func trayGetApp() *App        { return nil }
func trayAvailable() bool     { return false }

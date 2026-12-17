//go:build !linux

package main

func lockAppInstance() (func(), error) {
	return func() {}, nil
}

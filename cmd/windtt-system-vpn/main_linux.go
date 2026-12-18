package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"wdtt/internal/systemvpn"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer cancel()
	var err error
	if len(os.Args) == 2 && strings.HasPrefix(os.Args[1], "--application=") {
		policy := strings.TrimPrefix(os.Args[1], "--application=")
		err = systemvpn.ServeApplication(ctx, os.Stdin, os.Stdout, policy)
	} else if len(os.Args) == 1 {
		err = systemvpn.Serve(ctx, os.Stdin, os.Stdout)
	} else {
		err = fmt.Errorf("неизвестный режим помощника WinDTT")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

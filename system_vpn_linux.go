package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"wdtt/internal/systemvpn"
)

const systemVPNHelper = "/usr/libexec/windtt-system-vpn"

func openSystemVPN(extra ...string) (*systemVPN, error) {
	if _, err := os.Stat(systemVPNHelper); err != nil {
		return nil, errors.New("для системного VPN установите пакет WinDTT .deb")
	}
	cmd := exec.Command("/usr/bin/pkexec", append([]string{systemVPNHelper}, extra...)...)
	// A privileged helper must survive the GUI's death just long enough to
	// restore networking on EOF instead of receiving an abrupt kill signal.
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		input.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		input.Close()
		output.Close()
		return nil, err
	}
	dec, enc := json.NewDecoder(output), json.NewEncoder(input)
	nextReply := func() error {
		var reply systemvpn.Reply
		if err := dec.Decode(&reply); err != nil {
			return fmt.Errorf("служба системного VPN недоступна: %w", err)
		}
		if reply.Error != "" {
			return errors.New(reply.Error)
		}
		return nil
	}
	if err := nextReply(); err != nil {
		input.Close()
		output.Close()
		var exit *exec.ExitError
		if waitErr := cmd.Wait(); errors.As(waitErr, &exit) && exit.ExitCode() == 126 {
			return nil, errors.New("подтверждение прав для системного VPN отменено")
		}
		return nil, err
	}
	return &systemVPN{
		send: func(request systemvpn.Request) error {
			if err := enc.Encode(request); err != nil {
				return fmt.Errorf("служба системного VPN недоступна: %w", err)
			}
			return nextReply()
		},
		close: func() error {
			_ = input.Close()
			if len(extra) > 0 {
				// The root supervisor keeps routing the entire scope until
				// the launcher and any surviving application children exit.
				_ = output.Close()
				return cmd.Process.Release()
			}
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			select {
			case err := <-done:
				return err
			case <-time.After(35 * time.Second):
				return errors.New("служба системного VPN не подтвердила восстановление маршрутов")
			}
		},
	}, nil
}

func runSplitApplication(policy string, args []string) (err error) {
	if (policy != "proxy" && policy != "direct") || len(args) == 0 {
		return errors.New("использование: windtt --app-route=proxy|direct -- программа [аргументы]")
	}
	session, err := openSystemVPN("--application=" + policy)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, session.close()) }()
	program := exec.Command(args[0], args[1:]...)
	program.Stdin, program.Stdout, program.Stderr = os.Stdin, os.Stdout, os.Stderr
	return program.Run()
}

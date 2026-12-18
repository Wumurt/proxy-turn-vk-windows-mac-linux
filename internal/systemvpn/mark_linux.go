package systemvpn

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	cgroupMount = "/sys/fs/cgroup"
	socketMark  = 0x57445454
)

// These fields use the layout of bpf_insn and the beginning of bpf_attr.
// Only SOCK_CREATE is attached: the mark is assigned before routing selects
// a source address. Marking packets in OUTPUT is too late for that selection.
type bpfInstruction struct {
	code   uint8
	regs   uint8
	offset int16
	value  int32
}

type bpfProgramLoad struct {
	programType  uint32
	count        uint32
	instructions uint64
	license      uint64
	logLevel     uint32
	logSize      uint32
	logBuffer    uint64
	kernel       uint32
	flags        uint32
	name         [16]byte
	ifindex      uint32
	attachType   uint32
}

type bpfLinkCreate struct {
	programFD  uint32
	targetFD   uint32
	attachType uint32
	flags      uint32
}

func attachSocketMark(targetFD, mark int) (int, error) {
	instructions := [...]bpfInstruction{
		{code: unix.BPF_ST | unix.BPF_MEM | unix.BPF_W, regs: 1, offset: 16, value: int32(mark)}, // bpf_sock.mark
		{code: unix.BPF_ALU64 | unix.BPF_MOV | unix.BPF_K, value: 1},                             // allow
		{code: unix.BPF_JMP | unix.BPF_EXIT},
	}
	license := [...]byte{'G', 'P', 'L', 0}
	logBuffer := make([]byte, 4096)
	var pin runtime.Pinner
	pin.Pin(&instructions[0])
	pin.Pin(&license[0])
	pin.Pin(&logBuffer[0])
	defer pin.Unpin()
	load := bpfProgramLoad{
		programType:  unix.BPF_PROG_TYPE_CGROUP_SOCK,
		count:        uint32(len(instructions)),
		instructions: uint64(uintptr(unsafe.Pointer(&instructions[0]))),
		license:      uint64(uintptr(unsafe.Pointer(&license[0]))),
		logLevel:     1,
		logSize:      uint32(len(logBuffer)),
		logBuffer:    uint64(uintptr(unsafe.Pointer(&logBuffer[0]))),
		attachType:   unix.BPF_CGROUP_INET_SOCK_CREATE,
	}
	program, _, errno := unix.Syscall(unix.SYS_BPF, unix.BPF_PROG_LOAD, uintptr(unsafe.Pointer(&load)), unsafe.Sizeof(load))
	if errno != 0 {
		return -1, fmt.Errorf("загрузка маркировки cgroup BPF: %w %s", errno,
			strings.TrimRight(string(logBuffer), "\x00\n"))
	}
	defer unix.Close(int(program))
	args := bpfLinkCreate{programFD: uint32(program), targetFD: uint32(targetFD), attachType: unix.BPF_CGROUP_INET_SOCK_CREATE}
	link, _, errno := unix.Syscall(unix.SYS_BPF, unix.BPF_LINK_CREATE, uintptr(unsafe.Pointer(&args)), unsafe.Sizeof(args))
	if errno != 0 {
		return -1, fmt.Errorf("подключение маркировки cgroup BPF: %w", errno)
	}
	return int(link), nil
}

func processCgroup(pid int) (string, error) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", pid))
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		path, ok := strings.CutPrefix(line, "0::")
		if ok && filepath.IsAbs(path) {
			return filepath.Join(cgroupMount, path), nil
		}
	}
	return "", fmt.Errorf("для системного VPN нужен cgroup v2")
}

func moveProcess(pid int, cgroup string) error {
	return os.WriteFile(filepath.Join(cgroup, "cgroup.procs"), []byte(strconv.Itoa(pid)), 0)
}

// enterControlGroup runs before the GUI launches the engine.
func enterControlGroup(pid int) (func(), error) {
	return enterMarkedGroup(pid, socketMark, false)
}

func enterMarkedGroup(pid, mark int, drain bool) (func(), error) {
	original, err := processCgroup(pid)
	if err != nil {
		return nil, err
	}
	group := filepath.Join(cgroupMount, fmt.Sprintf("windtt-%d.scope", pid))
	if err = os.Mkdir(group, 0o755); err != nil {
		return nil, err
	}
	fd, err := unix.Open(group, unix.O_DIRECTORY|unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		_ = os.Remove(group)
		return nil, err
	}
	link, err := attachSocketMark(fd, mark)
	_ = unix.Close(fd)
	if err != nil {
		_ = os.Remove(group)
		return nil, err
	}
	if err := moveProcess(pid, group); err != nil {
		_ = unix.Close(link)
		_ = os.Remove(group)
		return nil, err
	}
	return func() {
		if drain {
			// A browser can leave children after its initial process exits.
			// Keep both the mark and the application firewall until they exit.
			for {
				data, err := os.ReadFile(filepath.Join(group, "cgroup.procs"))
				if err != nil || len(strings.Fields(string(data))) == 0 {
					break
				}
				time.Sleep(150 * time.Millisecond)
			}
			_ = unix.Close(link)
			_ = os.Remove(group)
			return
		}
		_ = unix.Close(link)
		// Move remaining descendants before removing the transient group.
		data, _ := os.ReadFile(filepath.Join(group, "cgroup.procs"))
		for _, line := range strings.Fields(string(data)) {
			if member, err := strconv.Atoi(line); err == nil {
				_ = moveProcess(member, original)
			}
		}
		_ = os.Remove(group)
	}, nil
}

package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

type fakeTerminal struct {
	t       *testing.T
	master  *os.File
	cmd     *exec.Cmd
	mu      sync.Mutex
	output  bytes.Buffer
	replies map[string]string
	exited  chan error
}

func ptyIoctl(file *os.File, request uintptr, argument unsafe.Pointer) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), request, uintptr(argument)); errno != 0 {
		return errno
	}
	return nil
}

func startOnFakeTerminal(t *testing.T, cols, rows int, replies map[string]string, env []string, args ...string) *fakeTerminal {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping terminal tests in short mode")
	}
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no pseudo-terminals here: %v", err)
	}
	t.Cleanup(func() { master.Close() })
	var unlock, number int32
	if err := ptyIoctl(master, syscall.TIOCSPTLCK, unsafe.Pointer(&unlock)); err != nil {
		t.Fatal(err)
	}
	if err := ptyIoctl(master, syscall.TIOCGPTN, unsafe.Pointer(&number)); err != nil {
		t.Fatal(err)
	}
	size := struct{ Rows, Cols, PixelWidth, PixelHeight uint16 }{uint16(rows), uint16(cols), 640, 480}
	if err := ptyIoctl(master, syscall.TIOCSWINSZ, unsafe.Pointer(&size)); err != nil {
		t.Fatal(err)
	}
	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer slave.Close()

	ft := &fakeTerminal{t: t, master: master, replies: replies, exited: make(chan error, 1)}
	ft.cmd = exec.Command(built(t), args...)
	ft.cmd.Stdin, ft.cmd.Stdout, ft.cmd.Stderr = slave, slave, slave
	ft.cmd.Env = append(os.Environ(), env...)
	ft.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := ft.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ft.cmd.Process.Kill() })
	go func() { ft.exited <- ft.cmd.Wait() }()
	go func() {
		buf := make([]byte, 65536)
		answered := map[string]int{}
		for {
			n, err := master.Read(buf)
			if n > 0 {
				ft.mu.Lock()
				ft.output.Write(buf[:n])
				text := ft.output.String()
				ft.mu.Unlock()
				for question, reply := range ft.replies {
					for answered[question] < strings.Count(text, question) {
						answered[question]++
						master.Write([]byte(reply))
					}
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return ft
}

func (ft *fakeTerminal) text() string {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	return ft.output.String()
}

func (ft *fakeTerminal) wait(what string, ready func(output string) bool) string {
	ft.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		output := ft.text()
		if ready(output) {
			return output
		}
		if time.Now().After(deadline) {
			tail := output[max(len(output)-600, 0):]
			ft.t.Fatalf("timed out waiting for %s; the last output was:\n%q", what, tail)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (ft *fakeTerminal) quit() string {
	ft.t.Helper()
	ft.master.Write([]byte("q"))
	select {
	case err := <-ft.exited:
		if err != nil {
			ft.t.Fatalf("specto exited with %v", err)
		}
	case <-time.After(10 * time.Second):
		ft.t.Fatal("specto did not exit after q")
	}
	time.Sleep(50 * time.Millisecond)
	return ft.text()
}

func emptyConfig(t *testing.T, content string) []string {
	t.Helper()
	dir := t.TempDir()
	if content != "" {
		writeConfig(t, dir, content)
	}
	return []string{"XDG_CONFIG_HOME=" + dir}
}

func TestSixelImagesOnATerminalThatSupportsThem(t *testing.T) {
	replies := map[string]string{"\x1b[16t": "\x1b[6;20;10t", "\x1b[c": "\x1b[?62;4;6;22c"}
	ft := startOnFakeTerminal(t, 80, 40, replies, emptyConfig(t, ""), "--demo")

	ft.wait("the ticket", func(output string) bool { return strings.Contains(output, "Rendering test ticket") })
	ft.master.Write([]byte("n"))
	output := ft.wait("the lighthouse as a sixel image", func(output string) bool {
		return strings.Contains(output, "\x1bP0;1;0q\"1;1;480;300")
	})
	if !strings.Contains(output, "\x1b[1;2H\x1bP0;1;0q\"1;1;480;300") {
		t.Error("after n the image is not drawn at the top of the pane")
	}
	if strings.Contains(output, "▀") {
		t.Error("block characters were used on a sixel terminal")
	}

	ft.master.Write([]byte("\r"))
	ft.wait("the full-pane view", func(output string) bool { return strings.Contains(output, "Esc back") })

	ft.master.Write([]byte("q"))
	ft.wait("the ticket again", func(output string) bool {
		return strings.Contains(output[strings.LastIndex(output, "Esc back"):], "n/N image")
	})
	select {
	case <-ft.exited:
		t.Fatal("q closed specto while an image was open; it should only close the image")
	default:
	}
	output = ft.quit()
	if !strings.HasSuffix(output, "\x1b[?1006l\x1b[?1000l\x1b[?25h\x1b[?1049l") {
		t.Errorf("terminal was not restored; output ends %q", output[max(len(output)-60, 0):])
	}
}

func TestBlockImagesOnATerminalThatSaysNothing(t *testing.T) {
	ft := startOnFakeTerminal(t, 80, 40, nil, emptyConfig(t, ""), "--demo")
	ft.wait("the ticket", func(output string) bool { return strings.Contains(output, "Rendering test ticket") })
	ft.master.Write([]byte("n"))
	output := ft.wait("the lighthouse as block characters", func(output string) bool { return strings.Contains(output, "▀") })
	if strings.Contains(output, "\x1bP0;1;0q") {
		t.Error("sixel data was sent to a terminal that did not ask for it")
	}
	ft.quit()
}

func TestImagesCanBeTurnedOff(t *testing.T) {
	replies := map[string]string{"\x1b[16t": "\x1b[6;20;10t", "\x1b[c": "\x1b[?62;4c"}
	ft := startOnFakeTerminal(t, 80, 40, replies, emptyConfig(t, `{"images": "off"}`), "--demo")
	ft.wait("the ticket", func(output string) bool { return strings.Contains(output, "Rendering test ticket") })
	ft.master.Write([]byte("n"))
	ft.wait("the image placeholder", func(output string) bool { return strings.Contains(output, "[image: A small test image]") })
	time.Sleep(600 * time.Millisecond)
	output := ft.quit()
	if strings.Contains(output, "\x1bP0;1;0q") || strings.Contains(output, "▀") || strings.Contains(output, "\x1b[16t") {
		t.Error("images were drawn or asked about although they are turned off")
	}
}

package term

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

type Size struct {
	Cols        int
	Rows        int
	PixelWidth  int
	PixelHeight int
}

type Terminal struct {
	file  *os.File
	saved syscall.Termios
	raw   bool
}

func ioctl(fd uintptr, request uintptr, argument unsafe.Pointer) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, request, uintptr(argument)); errno != 0 {
		return errno
	}
	return nil
}

func IsTerminal(file *os.File) bool {
	var state syscall.Termios
	return ioctl(file.Fd(), syscall.TCGETS, unsafe.Pointer(&state)) == nil
}

func Open() (*Terminal, error) {
	file, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("no terminal to draw on: %w", err)
	}
	return &Terminal{file: file}, nil
}

func (t *Terminal) Raw() error {
	if t.raw {
		return nil
	}
	if err := ioctl(t.file.Fd(), syscall.TCGETS, unsafe.Pointer(&t.saved)); err != nil {
		return fmt.Errorf("cannot read terminal settings: %w", err)
	}
	state := t.saved
	state.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	state.Oflag &^= syscall.OPOST
	state.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	state.Cflag &^= syscall.CSIZE | syscall.PARENB
	state.Cflag |= syscall.CS8
	state.Cc[syscall.VMIN] = 1
	state.Cc[syscall.VTIME] = 0
	if err := ioctl(t.file.Fd(), syscall.TCSETS, unsafe.Pointer(&state)); err != nil {
		return fmt.Errorf("cannot change terminal settings: %w", err)
	}
	t.raw = true
	return nil
}

func (t *Terminal) Restore() error {
	if !t.raw {
		return nil
	}
	t.raw = false
	return ioctl(t.file.Fd(), syscall.TCSETS, unsafe.Pointer(&t.saved))
}

func (t *Terminal) Size() (Size, error) {
	var ws struct {
		Rows, Cols, PixelWidth, PixelHeight uint16
	}
	if err := ioctl(t.file.Fd(), syscall.TIOCGWINSZ, unsafe.Pointer(&ws)); err != nil {
		return Size{}, fmt.Errorf("cannot read the terminal size: %w", err)
	}
	return Size{Cols: int(ws.Cols), Rows: int(ws.Rows), PixelWidth: int(ws.PixelWidth), PixelHeight: int(ws.PixelHeight)}, nil
}

func (t *Terminal) Read(p []byte) (int, error) {
	return t.file.Read(p)
}

func (t *Terminal) Write(p []byte) (int, error) {
	return t.file.Write(p)
}

func (t *Terminal) Close() error {
	return t.file.Close()
}

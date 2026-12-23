package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/lxn/win"
)

const defaultCmd = "shutdown /s /f /t 0"

type options struct {
	hours      int
	minutes    int
	seconds    int
	cmd        string
	noMinimize bool
}

func parseFlags(args []string) (options, bool, error) {
	var opts options
	var help bool
	fs := flag.NewFlagSet("off", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // ошибку печатаем сами в main, без дубля от flag
	fs.IntVar(&opts.hours, "h", 0, "часы")
	fs.IntVar(&opts.minutes, "m", 0, "минуты")
	fs.IntVar(&opts.seconds, "s", 0, "секунды")
	fs.StringVar(&opts.cmd, "cmd", "", "команда вместо shutdown")
	fs.BoolVar(&opts.noMinimize, "no-minimize", false, "не сворачивать окно при старте")
	fs.BoolVar(&help, "help", false, "показать справку")
	fs.Usage = func() {}
	if err := fs.Parse(args); err != nil {
		return opts, false, err
	}
	if opts.hours < 0 || opts.minutes < 0 || opts.seconds < 0 {
		return opts, false, fmt.Errorf("время не может быть отрицательным")
	}
	return opts, help, nil
}

const usageText = `Off — таймер выключения Windows.

Использование:
  off.exe [-h ЧАСЫ] [-m МИНУТЫ] [-s СЕКУНДЫ] [--cmd КОМАНДА] [--no-minimize]

  -h, -m, -s     время до выключения (комбинируются, напр. -h 1 -m 30)
  --cmd          произвольная команда вместо shutdown /s /f /t 0
  --no-minimize  не сворачивать окно при запуске с параметрами
  --help         эта справка

Без параметров открывается окно ручной настройки.
`

var (
	kernel32                  = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleWindow      = kernel32.NewProc("GetConsoleWindow")
	procGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
)

// detachIfConsole освобождает терминал в GUI-режиме: exe консольной подсистемы,
// и шелл ждёт его завершения, поэтому перезапускаем себя без консоли
// (DETACHED_PROCESS) и выходим. Если консоль создана для нас (двойной клик),
// скрываем её окно; чужой терминал скрывать нельзя.
func detachIfConsole() bool {
	hwnd, _, _ := procGetConsoleWindow.Call()
	if hwnd == 0 {
		return false // консоли нет — это уже detached-копия, работаем сами
	}
	var pids [4]uint32
	n, _, _ := procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
	if n == 1 {
		win.ShowWindow(win.HWND(hwnd), win.SW_HIDE)
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	c := exec.Command(exe, os.Args[1:]...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x00000008} // DETACHED_PROCESS
	if c.Start() != nil {
		return false
	}
	return true
}

func runCmd(custom string) {
	var c *exec.Cmd
	if custom == "" || custom == defaultCmd {
		c = exec.Command("shutdown", "/s", "/f", "/t", "0")
	} else {
		c = exec.Command("cmd", "/c", custom)
	}
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if err := c.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "не удалось запустить команду:", err)
		return
	}
	go c.Wait()
}

func main() {
	opts, help, err := parseFlags(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if help {
		fmt.Print(usageText)
		return
	}
	if detachIfConsole() {
		return
	}

	runtime.LockOSThread()
	win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED)
	gdiplusInit()
	defer gdiplusShutdown()

	app, err := newApp(opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ошибка интерфейса:", err)
		os.Exit(1)
	}

	total := opts.hours*3600 + opts.minutes*60 + opts.seconds
	if total > 0 {
		app.beginCountdown(total, !opts.noMinimize)
	} else {
		app.showSetup()
	}
	app.run()
}

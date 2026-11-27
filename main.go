package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"syscall"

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

func printUsage() {
	fmt.Println(`Off — таймер выключения Windows.

Использование:
  off.exe [-h ЧАСЫ] [-m МИНУТЫ] [-s СЕКУНДЫ] [--cmd КОМАНДА] [--no-minimize]

  -h, -m, -s     время до выключения (комбинируются, напр. -h 1 -m 30)
  --cmd          произвольная команда вместо shutdown /s /f /t 0
  --no-minimize  не сворачивать окно при запуске с параметрами
  --help         эта справка

Без параметров открывается окно ручной настройки.`)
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
	runtime.LockOSThread()
	win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED)
	gdiplusInit()
	defer gdiplusShutdown()

	opts, help, err := parseFlags(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if help {
		printUsage()
		return
	}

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

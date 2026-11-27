package main

import (
	"sync"
	"time"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/lxn/win"
)

type App struct {
	mw             *walk.MainWindow
	setupPanel     *walk.Composite
	countdownPanel *walk.Composite

	hourEdit      *walk.NumberEdit
	minEdit       *walk.NumberEdit
	secEdit       *walk.NumberEdit
	cmdEdit       *walk.LineEdit
	customCheck   *walk.CheckBox
	minimizeCheck *walk.CheckBox
	startBtn      *walk.PushButton

	ringWidget *walk.CustomWidget
	pauseBtn   *walk.PushButton
	cancelBtn  *walk.PushButton
	ring       *ringView

	cmd       string
	total     time.Duration
	deadline  time.Time
	remaining time.Duration
	paused    bool
	timerDone chan struct{}
	mu        sync.Mutex
	lastLabel string
	minimized bool
}

func newApp(opts options) (*App, error) {
	a := &App{ring: new(ringView), cmd: opts.cmd}
	if a.cmd == "" {
		a.cmd = defaultCmd
	}

	appIcon, _ := walk.NewIconFromResourceId(2)

	var mw *walk.MainWindow
	cfg := MainWindow{
		AssignTo:   &mw,
		Icon:       appIcon,
		Title:      "Off — таймер",
		Font:       Font{Family: "Segoe UI", PointSize: 9},
		MinSize:    Size{300, 360},
		MaxSize:    Size{300, 360},
		Size:       Size{300, 360},
		Visible:    false,
		Background: SolidColorBrush{Color: walk.RGB(255, 255, 255)},
		Layout:     VBox{MarginsZero: true, SpacingZero: true},
		Children: []Widget{
			a.setupComposite(),
			a.countdownComposite(),
		},
	}
	if err := cfg.Create(); err != nil {
		return nil, err
	}
	a.mw = mw

	// Поле команды доступно только при включённой галочке «Своя команда»
	custom := a.cmd != defaultCmd
	a.customCheck.SetChecked(custom)
	a.cmdEdit.SetEnabled(custom)

	hwnd := mw.Handle()
	style := win.GetWindowLong(hwnd, win.GWL_STYLE)
	style &^= win.WS_MAXIMIZEBOX | win.WS_THICKFRAME
	win.SetWindowLong(hwnd, win.GWL_STYLE, style)
	win.SetWindowPos(hwnd, 0, 0, 0, 0, 0,
		win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_NOZORDER|win.SWP_FRAMECHANGED)

	sw := int(win.GetSystemMetrics(win.SM_CXSCREEN))
	sh := int(win.GetSystemMetrics(win.SM_CYSCREEN))
	b := mw.BoundsPixels()
	mw.SetBoundsPixels(walk.Rectangle{
		X: (sw - b.Width) / 2, Y: (sh - b.Height) / 2,
		Width: b.Width, Height: b.Height,
	})

	mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		a.stopTimer()
		a.ring.dispose()
	})

	return a, nil
}

func (a *App) setupComposite() Composite {
	timeField := func(label string, edit **walk.NumberEdit, max float64) Composite {
		return Composite{
			Layout: VBox{MarginsZero: true, Spacing: 2},
			Children: []Widget{
				Label{Text: label},
				NumberEdit{
					AssignTo: edit, MinValue: 0, MaxValue: max,
					Decimals: 0, SpinButtonsVisible: true, Value: 0,
				},
			},
		}
	}
	return Composite{
		AssignTo: &a.setupPanel,
		Layout:   VBox{Margins: Margins{Left: 14, Top: 14, Right: 14, Bottom: 14}, Spacing: 8},
		Children: []Widget{
			Label{Text: "Время до выключения", Font: Font{Family: "Segoe UI", PointSize: 9, Bold: true}},
			Composite{
				Layout: HBox{MarginsZero: true, Spacing: 8},
				Children: []Widget{
					timeField("Часы", &a.hourEdit, 23),
					timeField("Минуты", &a.minEdit, 59),
					timeField("Секунды", &a.secEdit, 59),
				},
			},
			CheckBox{AssignTo: &a.customCheck, Text: "Своя команда", Alignment: AlignHNearVCenter, OnCheckedChanged: a.onCustomCheckedChanged},
			LineEdit{AssignTo: &a.cmdEdit, Text: a.cmd, CueBanner: defaultCmd},
			CheckBox{AssignTo: &a.minimizeCheck, Text: "Свернуть при старте", Alignment: AlignHNearVCenter},
			VSpacer{StretchFactor: 1},
			PushButton{AssignTo: &a.startBtn, Text: "Старт", OnClicked: a.onStart},
		},
	}
}

func (a *App) countdownComposite() Composite {
	return Composite{
		AssignTo: &a.countdownPanel,
		Visible:  false,
		Layout:   VBox{Margins: Margins{Left: 10, Top: 10, Right: 10, Bottom: 10}, Spacing: 8},
		Children: []Widget{
			CustomWidget{
				AssignTo:            &a.ringWidget,
				PaintPixels:         a.ring.paint,
				PaintMode:           PaintBuffered,
				InvalidatesOnResize: true,
				MinSize:             Size{200, 200},
				StretchFactor:       1,
			},
			Composite{
				Layout: HBox{MarginsZero: true, Spacing: 8},
				Children: []Widget{
					PushButton{AssignTo: &a.pauseBtn, Text: "Пауза", OnClicked: a.togglePause},
					PushButton{AssignTo: &a.cancelBtn, Text: "Отмена", OnClicked: a.cancel},
				},
			},
		},
	}
}

// Включает/отключает поле ввода команды по галочке «Своя команда»
func (a *App) onCustomCheckedChanged() {
	a.cmdEdit.SetEnabled(a.customCheck.Checked())
}

func (a *App) onStart() {
	total := int(a.hourEdit.Value())*3600 + int(a.minEdit.Value())*60 + int(a.secEdit.Value())
	if total <= 0 {
		walk.MsgBox(a.mw, "Off", "Укажите время больше нуля.", walk.MsgBoxOK|walk.MsgBoxIconWarning)
		return
	}
	if !a.customCheck.Checked() {
		a.cmd = defaultCmd
	} else {
		a.cmd = a.cmdEdit.Text()
		if a.cmd == "" {
			a.cmd = defaultCmd
		}
	}
	a.switchToCountdown()
	a.startTimer(total)
	if a.minimizeCheck.Checked() {
		win.ShowWindow(a.mw.Handle(), win.SW_MINIMIZE)
	}
}

func (a *App) switchToCountdown() {
	a.setupPanel.SetVisible(false)
	a.countdownPanel.SetVisible(true)
	a.mw.RequestLayout()
}

func (a *App) beginCountdown(totalSec int, minimized bool) {
	a.switchToCountdown()
	a.startTimer(totalSec)
	a.minimized = minimized
}

func (a *App) showSetup() {
	a.setupPanel.SetVisible(true)
	a.countdownPanel.SetVisible(false)
	a.minimized = false
	a.mw.RequestLayout()
}

func (a *App) run() {
	if a.minimized {
		win.ShowWindow(a.mw.Handle(), win.SW_SHOWMINIMIZED)
	} else {
		a.mw.Show()
	}
	a.mw.Run()
}

package main

import (
	"strings"
	"sync"
	"time"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/lxn/win"
)

var actions = []struct{ title, cmd string }{
	{"Выключить", defaultCmd},
	{"Перезагрузить", "shutdown /r /f /t 0"},
	{"Гибернация", "shutdown /h /f"},
	{"Своя команда", ""},
}

type App struct {
	mw             *walk.MainWindow
	setupPanel     *walk.Composite
	countdownPanel *walk.Composite

	hourEdit      *walk.NumberEdit
	minEdit       *walk.NumberEdit
	secEdit       *walk.NumberEdit
	actionBox     *walk.ComboBox
	cmdEdit       *walk.LineEdit
	minimizeCheck *walk.CheckBox
	startBtn      *walk.PushButton

	ringWidget  *walk.CustomWidget
	pauseBtn    *walk.PushButton
	cancelBtn   *walk.PushButton
	actionLabel *walk.Label
	ring        *ringView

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
	a.actionBox.CurrentIndexChanged().Attach(a.onActionChanged)

	// Выбор действия: пресет или «Своя команда» (поле видно только для неё)
	idx := len(actions) - 1
	for i, act := range actions {
		if act.cmd != "" && act.cmd == a.cmd {
			idx = i
			break
		}
	}
	a.actionBox.SetCurrentIndex(idx)
	a.cmdEdit.SetVisible(idx == len(actions)-1)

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
	titles := make([]string, len(actions))
	for i, act := range actions {
		titles[i] = act.title
	}
	timeField := func(label string, edit **walk.NumberEdit, max float64) Composite {
		return Composite{
			Layout: VBox{MarginsZero: true, Spacing: 2},
			Children: []Widget{
				Label{Text: label, TextColor: walk.RGB(120, 120, 120)},
				NumberEdit{
					AssignTo: edit, MinValue: 0, MaxValue: max,
					Decimals: 0, SpinButtonsVisible: true, Value: 0,
					Font: Font{Family: "Segoe UI", PointSize: 14},
				},
			},
		}
	}
	preset := func(text string, h, m, s float64) PushButton {
		return PushButton{
			Text:    text,
			MaxSize: Size{Width: 50},
			OnClicked: func() {
				a.hourEdit.SetValue(h)
				a.minEdit.SetValue(m)
				a.secEdit.SetValue(s)
			},
		}
	}
	return Composite{
		AssignTo: &a.setupPanel,
		Layout:   VBox{Margins: Margins{Left: 14, Top: 14, Right: 14, Bottom: 14}, Spacing: 8},
		Children: []Widget{
			Label{Text: "Время", Font: Font{Family: "Segoe UI", PointSize: 9, Bold: true}},
			Composite{
				Layout: HBox{MarginsZero: true, Spacing: 8},
				Children: []Widget{
					timeField("Часы", &a.hourEdit, 23),
					timeField("Минуты", &a.minEdit, 59),
					timeField("Секунды", &a.secEdit, 59),
				},
			},
			Composite{
				Layout: HBox{MarginsZero: true, Spacing: 4},
				Children: []Widget{
					preset("5 мин", 0, 5, 0),
					preset("15 мин", 0, 15, 0),
					preset("30 мин", 0, 30, 0),
					preset("1 ч", 1, 0, 0),
					preset("2 ч", 2, 0, 0),
				},
			},
			Label{Text: "Действие", Font: Font{Family: "Segoe UI", PointSize: 9, Bold: true}},
			ComboBox{AssignTo: &a.actionBox, Model: titles, CurrentIndex: 0},
			LineEdit{AssignTo: &a.cmdEdit, Text: a.cmd, CueBanner: defaultCmd, Visible: false},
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
			Label{AssignTo: &a.actionLabel, Alignment: AlignHCenterVNear, TextColor: walk.RGB(120, 120, 120)},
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

// Поле команды видно только для пункта «Своя команда»
func (a *App) onActionChanged() {
	a.cmdEdit.SetVisible(a.actionBox.CurrentIndex() == len(actions)-1)
	a.mw.RequestLayout()
}

func (a *App) onStart() {
	total := int(a.hourEdit.Value())*3600 + int(a.minEdit.Value())*60 + int(a.secEdit.Value())
	if total <= 0 {
		walk.MsgBox(a.mw, "Off", "Укажите время больше нуля.", walk.MsgBoxOK|walk.MsgBoxIconWarning)
		return
	}
	if i := a.actionBox.CurrentIndex(); i == len(actions)-1 {
		a.cmd = strings.TrimSpace(a.cmdEdit.Text())
		if a.cmd == "" {
			a.cmd = defaultCmd
		}
	} else {
		a.cmd = actions[i].cmd
	}
	a.switchToCountdown()
	a.startTimer(total)
	if a.minimizeCheck.Checked() {
		win.ShowWindow(a.mw.Handle(), win.SW_MINIMIZE)
	}
}

func (a *App) actionCaption() string {
	switch a.cmd {
	case actions[0].cmd:
		return "Выключение"
	case actions[1].cmd:
		return "Перезагрузка"
	case actions[2].cmd:
		return "Гибернация"
	}
	return a.cmd
}

func (a *App) switchToCountdown() {
	a.actionLabel.SetText(a.actionCaption())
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

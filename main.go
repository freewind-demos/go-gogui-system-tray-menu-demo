package main

import (
	// embed 把托盘图标打包进二进制，运行时不用读磁盘。
	_ "embed"
	// log 打印创建托盘失败的原因。
	"log"

	// gui 提供窗口、托盘、菜单这些控件和能力。
	"github.com/go-gui-org/go-gui/gui"
	// backend 负责真正启动桌面窗口和事件循环。
	"github.com/go-gui-org/go-gui/gui/backend"
)

// trayIcon 是 44×44 的图标：蓝色圆角方块加三条白杠。
//
//go:embed assets/tray.png
var trayIcon []byte

// App 是窗口状态。
type App struct {
	// Status 显示在窗口正中，记录托盘菜单最后一次被点了哪一项。
	Status string
	// Tray 是托盘句柄，菜单动作里要用它刷新菜单。
	Tray *gui.SystemTrayHandle
}

func main() {
	// 深色主题，托盘图标在深色菜单栏上也看得清。
	gui.SetTheme(gui.ThemeDark)

	// 用显式的 App，而不是单窗口的便捷入口，因为托盘要挂到 App 上。
	app := gui.NewApp()
	// 关掉窗口不退出：只有托盘也被移除时才退出。
	app.ExitMode = gui.ExitOnTrayRemoved

	// 主窗口。
	w := gui.NewWindow(gui.WindowCfg{
		State:  &App{Status: "托盘已就绪"},
		Title:  "go-gui - 系统托盘",
		Width:  520,
		Height: 320,
		// 点关闭按钮时收进托盘，而不是退出。
		OnCloseRequest: hideToTray,
		// OnInit 只在窗口创建时跑一次，托盘也在这里创建。
		OnInit: func(w *gui.Window) {
			w.SetView(view)

			// 创建托盘图标。菜单里的项由 trayMenu 生成。
			tray, err := app.SetSystemTray(gui.SystemTrayCfg{
				// 鼠标悬停时显示的提示。
				Tooltip: "go-gui",
				// 图标数据。
				IconPNG: trayIcon,
				// 菜单内容。
				Menu: trayMenu(w),
				// 点菜单项时回调，参数是菜单项的 ID。
				OnAction: func(id string) {
					handleTrayAction(app, w, id)
				},
			})
			if err != nil {
				// 没有托盘就没有能把窗口找回来的入口，直接把失败原因显示出来。
				log.Printf("创建托盘失败: %v", err)
				w.QueueCommand(func(w *gui.Window) {
					gui.State[App](w).Status = "托盘不可用：" + err.Error()
				})
				return
			}
			// 句柄存进状态，菜单动作之后要用它刷新菜单。
			gui.State[App](w).Tray = tray
		},
	})

	// 启动事件循环。
	backend.RunApp(app, w)
}

// trayMenu 生成托盘菜单。窗口可见性不同，菜单项的可用状态也不同。
func trayMenu(w *gui.Window) []gui.NativeMenuItemCfg {
	// 当前窗口是否可见。
	visible := w.IsVisible()

	return []gui.NativeMenuItemCfg{
		// 菜单顶部放框架名，点不动，只是标题。
		{Text: "go-gui", Disabled: true},
		{Separator: true},
		// 已经可见时不用再显示。
		{ID: "show", Text: "显示窗口", Disabled: visible},
		// 已经隐藏时不用再隐藏。
		{ID: "hide", Text: "隐藏窗口", Disabled: !visible},
		// 分隔线，把窗口操作和收尾动作分开。
		{Separator: true},
		// 关于：点它会把窗口叫回来并更新状态文字。
		{ID: "about", Text: "关于"},
		{Separator: true},
		// 退出必须显式处理：窗口关闭只是隐藏。
		{ID: "quit", Text: "退出"},
	}
}

// handleTrayAction 处理托盘菜单的点击。
// 它在主线程上执行，所以可以直接操作窗口和界面状态。
func handleTrayAction(app *gui.App, w *gui.Window, id string) {
	switch id {
	case "quit":
		quitFromTray(app, w)
		return
	case "show":
		w.Show()
	case "hide":
		w.Hide()
	case "about":
		w.Show()
	case "":
		// 空 ID 是平台的「默认动作」：Windows 上左键单击托盘图标会走到这里。
		w.Show()
	}

	// 更新状态文字，这样点击菜单后能立刻看到反馈。
	app2 := gui.State[App](w)
	app2.Status = "托盘菜单：" + labelOf(id)

	// 窗口可见性变了，菜单项的禁用状态也要跟着变。
	if app2.Tray != nil {
		app.UpdateSystemTray(app2.Tray, gui.SystemTrayCfg{
			Tooltip:  "go-gui",
			IconPNG:  trayIcon,
			Menu:     trayMenu(w),
			OnAction: func(id string) { handleTrayAction(app, w, id) },
		})
	}
}

// labelOf 把菜单项 ID 换成给人看的名字。
func labelOf(id string) string {
	switch id {
	case "show":
		return "显示窗口"
	case "hide":
		return "隐藏窗口"
	case "about":
		return "关于"
	case "quit":
		return "退出"
	case "":
		return "单击图标"
	default:
		return id
	}
}

// hideToTray 响应窗口的关闭按钮：只隐藏窗口，托盘还在，所以进程不退出。
func hideToTray(w *gui.Window) {
	w.Hide()
}

// quitFromTray 真正退出：先摘掉托盘，再关掉所有窗口。
// ExitOnTrayRemoved 模式下，托盘和窗口都没了，进程才会结束。
func quitFromTray(app *gui.App, w *gui.Window) {
	if tray := gui.State[App](w).Tray; tray != nil {
		app.RemoveSystemTray(tray)
	}
	for _, win := range app.Windows() {
		win.Close()
	}
}

// view 生成窗口界面，每帧调用一次。
func view(w *gui.Window) gui.View {
	app := gui.State[App](w)
	theme := gui.CurrentTheme()

	return gui.Column(gui.ContainerCfg{
		Sizing: gui.FillFill,
		// 内容整体居中，窗口里只有一行状态和一颗按钮。
		HAlign:  gui.HAlignCenter,
		VAlign:  gui.VAlignMiddle,
		Spacing: gui.SpacingLarge,
		Color:   theme.ColorBackground,
		Content: []gui.View{
			// 控件名。
			gui.Text(gui.TextCfg{
				Text:      "系统托盘",
				TextStyle: theme.TextStyleDisplay,
			}),
			// 反馈行：显示托盘菜单最后一次点了什么。
			gui.Text(gui.TextCfg{
				Text:      app.Status,
				TextStyle: theme.TextStyleBody,
			}),
			// 主动收进托盘的入口，和窗口的关闭按钮效果一样。
			gui.TextButton("隐藏到托盘", func(ctx gui.EventCtx) {
				ctx.Window.Hide()
			}),
		},
	})
}
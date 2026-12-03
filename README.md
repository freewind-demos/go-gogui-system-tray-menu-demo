# Go + Go-Gui 系统托盘菜单演示

## ⚠️ 先说运行环境：Intel Mac 跑不起来

go-gui 从 **v0.99.0** 起砍掉了 darwin/amd64：macOS 后端改用 purego 调 AppKit / Metal，float 和 struct 传参依赖 arm64 trampoline，只在 Apple Silicon 上成立。在 Intel Mac 上，任何走到 `backend.Run` 的程序都会在**链接阶段**失败：

```
relocation target .../gui/backend.macOS_requires_arm64__Intel_Macs_are_not_supported not defined
```

这不是性能问题，也不是少装了什么，改代码绕不过去。`go vet`、交叉编译到 arm64、`gui/backend/soft` 离屏渲染都不受影响，只有真正开窗口不行。

想看到窗口，三条路：

- 换 Apple Silicon 的 Mac（本 demo 就是按 v0.101 写的，直接能跑）
- 换 Linux（X11）或 Windows，已在 Ubuntu 22.04 上验证过
- 把依赖降到 **v0.98.0** 及更早：那时的 macOS 后端是 cgo + Objective-C，Intel Mac 能编译能跑，但组件和 API 与 v0.101 有出入，代码要改

## 简介

菜单栏里常驻一个图标，悬停提示和菜单顶部都写着框架名 `go-gui`，点它弹出菜单：显示窗口、隐藏窗口、关于、退出。关闭窗口不会退出程序，只是收进托盘，再从菜单里叫回来。

在 macOS 上左键和右键点这个图标都会弹出同一套菜单；在 Linux 上左键没反应，右键才弹菜单。

## 快速开始

### 环境要求

- Go 1.26+
- Linux 需要 X11 和一套支持 StatusNotifierItem 的面板（XFCE、KDE 面板都行）
- macOS 需要 Apple Silicon（Intel Mac 见开头说明）

### 运行

```bash
# 下载依赖
go mod download

# 编译并运行，然后在菜单栏找蓝色图标
go run .
```

## 注意事项

- go-gui 的托盘只有**一套菜单**，没有区分左右键的回调。所以左键和右键弹出的是同一个菜单，做不出「左键一个菜单、右键另一个菜单」。Wails v3 有 `OnClick` / `OnRightClick`，这里没有对应物。
- Windows 上左键单击托盘图标会触发「默认动作」，`OnAction` 收到的 ID 是空字符串。demo 把空 ID 当作「显示窗口」处理；右键才是弹出菜单。
- Linux 走 StatusNotifierItem。实测（Ubuntu 22.04 + XFCE 面板）：左键点图标什么都不发生，因为 go-gui 对 SNI 的 `Activate` 是空实现；右键才弹菜单。菜单由面板绘制，样式跟着桌面主题走。
- `ExitMode` 设成了 `gui.ExitOnTrayRemoved`：关掉窗口进程不退出，托盘没了才退出。「退出」菜单项会先移除托盘、再关闭所有窗口。
- 创建托盘失败时会打印日志，窗口正中显示失败原因。这种环境下关掉窗口进程就结束了，没有托盘可以把窗口叫回来。

## 教程

1. **托盘挂在 App 上，不在窗口上**

   单窗口的 `gui.SimpleWindow` 够用，但托盘需要 `gui.App` 这个层级：`app.SetSystemTray` 只管一个应用一份的菜单栏图标。

   ```go
   app := gui.NewApp()
   app.ExitMode = gui.ExitOnTrayRemoved
   ```

2. **创建托盘**

   ```go
   tray, err := app.SetSystemTray(gui.SystemTrayCfg{
       Tooltip:  "go-gui 托盘菜单",
       IconPNG:  trayIcon,
       Menu:     trayMenu(w),
       OnAction: func(id string) { handleTrayAction(app, w, id) },
   })
   ```

   图标是 `//go:embed` 进来的 PNG，运行时不需要外部文件。`OnAction` 在主线程执行，可以直接改状态、操作窗口。

3. **菜单是纯数据**

   菜单项就是一个切片，`Separator` 画分隔线，`Disabled` 置灰，`Checked` 打勾，`Submenu` 嵌子菜单：

   ```go
   []gui.NativeMenuItemCfg{
       {ID: "show", Text: "显示窗口", Disabled: w.IsVisible()},
       {ID: "hide", Text: "隐藏窗口", Disabled: !w.IsVisible()},
       {Separator: true},
       {ID: "quit", Text: "退出"},
   }
   ```

   没有「菜单对象」，每次要给菜单换状态就重新生成一份数据。

4. **菜单状态跟着窗口走**

   窗口隐藏后「隐藏窗口」应该置灰，所以每次动作之后都用 `UpdateSystemTray` 换一份新菜单：

   ```go
   app.UpdateSystemTray(tray, gui.SystemTrayCfg{
       IconPNG:  trayIcon,
       Menu:     trayMenu(w),
       OnAction: func(id string) { handleTrayAction(app, w, id) },
   })
   ```

5. **生命周期**

   点窗口的关闭按钮走 `OnCloseRequest`，这里只调用 `w.Hide()`。真正退出要显式做三件事：移除托盘、关闭所有窗口；`OnAction` 里收到的是空 ID 时，说明是平台的默认动作（Windows 左键），也顺手把窗口显示出来。
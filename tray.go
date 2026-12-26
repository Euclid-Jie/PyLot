package main

import (
	"sync"

	"fyne.io/systray"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// trayController 负责系统托盘：双图标、右键菜单和左键点击。
//
// 消息循环由 main.go 在锁定 OS 线程的 goroutine 里启动。onReady 在该线程上建
// 菜单，点击回调也在该线程上同步执行，所以会阻塞的动作（等 Wails ctx 就绪）
// 一律另起 goroutine，不能卡住消息泵。
type trayController struct {
	app      *App
	ctxReady <-chan struct{}

	mu      sync.Mutex // 保护 running/ready，并串行化图标切换
	running int
	ready   bool
}

// newTray 构造托盘控制器，并在 systray.Run 之前注册左键点击。
func newTray(app *App, ctxReady <-chan struct{}) *trayController {
	t := &trayController{app: app, ctxReady: ctxReady}

	// 左键直接显示并聚焦主窗口，不做隐藏/显示切换；右键保持库默认菜单，
	// 因此不设 SetOnSecondaryTapped。
	//
	// 注册点必须在 systray.Run 之前：onReady 跑在独立 goroutine，而 handler 是
	// 库里的裸变量、由消息线程读取，只有消息线程 goroutine 启动才给出
	// happens-before 边（fyne.io/systray 的 systrayLeftClick 直接调用 tappedLeft）。
	systray.SetOnTapped(t.showWindow)
	return t
}

// onReady 建托盘图标和右键菜单，在锁定 OS 线程的消息循环里调用。
func (t *trayController) onReady() {
	systray.SetTitle("PyLot")
	systray.SetTooltip("PyLot")
	t.markReady()

	show := systray.AddMenuItem("显示主窗口", "")
	schedule := systray.AddMenuItem("定时任务", "")
	systray.AddSeparator()
	quit := systray.AddMenuItem("退出程序", "")

	go func() {
		<-t.ctxReady // 等 Wails ctx 就绪再处理点击
		for {
			select {
			case <-show.ClickedCh:
				t.raise()
			case <-schedule.ClickedCh:
				t.raise()
				wailsruntime.EventsEmit(t.app.ctx, "tray:schedule")
			case <-quit.ClickedCh:
				// 移除托盘图标，脚本和服务由 Wails 的 OnShutdown 统一清理。
				systray.Quit()
				wailsruntime.Quit(t.app.ctx)
				return
			}
		}
	}()
}

// showWindow 是左键回调：托盘消息线程上会被同步调用，因此只派发、不阻塞。
func (t *trayController) showWindow() {
	go t.raise()
}

// raise 显示并聚焦主窗口。点击可能早于 Wails 启动完成，先等 ctx 就绪。
func (t *trayController) raise() {
	<-t.ctxReady
	wailsruntime.WindowShow(t.app.ctx)
	wailsruntime.WindowUnminimise(t.app.ctx)
}

// onRunningChange 由 script 包在有脚本启停时回调，切换空闲/忙碌图标。
// 托盘就绪前的调用只记下计数，由 markReady 一次性应用，避免启动阶段丢状态
// （这时调 SetIcon 也只会因为 systray 未就绪而报错刷日志）。
func (t *trayController) onRunningChange(count int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.running = count
	t.applyIconLocked()
}

func (t *trayController) markReady() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ready = true
	t.applyIconLocked()
}

func (t *trayController) applyIconLocked() {
	if !t.ready {
		return
	}
	if t.running > 0 {
		systray.SetIcon(trayIconBusy)
		return
	}
	systray.SetIcon(trayIcon)
}

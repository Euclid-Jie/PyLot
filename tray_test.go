package main

import (
	"os"
	"strings"
	"testing"
)

// 这个文件锁住托盘点击契约——真正分发点击的是 systray 库的 Win32 窗口过程，
// 单元测试碰不到。
//
// getlantern/systray v1.2.2 把 WM_LBUTTONUP 和 WM_RBUTTONUP 都喂给 showMenu()，
// 左键只能弹菜单。fyne.io/systray（维护 fork）分开分发，但前提是接上
// SetOnTapped 且不设置 SetOnSecondaryTapped。

// TestTrayLeftClickShowsWindow：左键必须交给 showWindow，右键保持库默认菜单。
func TestTrayLeftClickShowsWindow(t *testing.T) {
	src := readSource(t, "tray.go")
	if !strings.Contains(src, "systray.SetOnTapped(t.showWindow)") {
		t.Fatal("tray.go 必须把 systray.SetOnTapped 接到 t.showWindow：左键显示窗口")
	}
	if strings.Contains(src, "systray.SetOnSecondaryTapped(") {
		t.Fatal("tray.go 不能让 SetOnSecondaryTapped 接管右键：它会顶掉菜单")
	}
	for _, name := range []string{"main.go", "tray.go"} {
		if strings.Contains(readSource(t, name), "getlantern/systray") {
			t.Fatalf("%s 必须用 fyne.io/systray：getlantern v1.2.2 没有点击回调", name)
		}
	}
	mod := readSource(t, "go.mod")
	if !strings.Contains(mod, "fyne.io/systray") || strings.Contains(mod, "getlantern/systray") {
		t.Fatal("go.mod 必须依赖 fyne.io/systray，且不再依赖 getlantern/systray")
	}
}

// TestTrayHandlerSetBeforeRun：handler 是库里的裸变量，由消息线程读取。
// 在 onReady（独立 goroutine）里赋值会和启动期落下的点击竞争；newTray 早于消息循环。
func TestTrayHandlerSetBeforeRun(t *testing.T) {
	src := readSource(t, "tray.go")
	newTrayAt := strings.Index(src, "func newTray(")
	onReadyAt := strings.Index(src, "func (t *trayController) onReady(")
	if newTrayAt < 0 || onReadyAt < 0 {
		t.Fatal("tray.go 必须仍然定义 newTray 和 onReady")
	}
	handlerAt := strings.Index(src, "systray.SetOnTapped")
	if handlerAt < 0 || handlerAt > onReadyAt {
		t.Fatal("SetOnTapped 属于 newTray，要在消息循环启动前注册（见 TestTrayLeftClickShowsWindow）")
	}

	mainSrc := readSource(t, "main.go")
	runAt := strings.Index(mainSrc, "systray.Run(")
	if runAt < 0 {
		t.Fatal("main.go 必须仍然启动 systray 消息循环")
	}
	trayAt := strings.Index(mainSrc, "newTray(app, ctxReady)")
	if trayAt < 0 || trayAt > runAt {
		t.Fatal("newTray 必须先于 systray.Run，点击回调才能就位")
	}
}

func TestTrayQuitIsNotBlockedByWindowClose(t *testing.T) {
	mainSrc := readSource(t, "main.go")
	if strings.Contains(mainSrc, "OnBeforeClose:") || !strings.Contains(mainSrc, "HideWindowOnClose: true") {
		t.Fatal("关窗隐藏应使用 HideWindowOnClose，OnBeforeClose 也会拦截托盘退出")
	}
	traySrc := readSource(t, "tray.go")
	_, quitCase, found := strings.Cut(traySrc, "case <-quit.ClickedCh:")
	if !found || !strings.Contains(quitCase, "wailsruntime.Quit(t.app.ctx)") {
		t.Fatal("托盘退出必须通过 Wails 触发 OnShutdown 清理")
	}
}

func readSource(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(data)
}

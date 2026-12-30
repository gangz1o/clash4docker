package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

func openDesktopInstaller(filePath string) error {
	clean := filepath.Clean(strings.TrimSpace(filePath))
	if clean == "" || clean == "." {
		return fmt.Errorf("安装包路径无效")
	}
	if strings.HasSuffix(strings.ToLower(clean), ".appimage") {
		_ = os.Chmod(clean, 0o755)
	}
	if err := mygo.Shell.OpenPath(clean); err != nil {
		if dirErr := mygo.Shell.OpenPath(filepath.Dir(clean)); dirErr == nil {
			return nil
		}
		return err
	}
	return nil
}

func (d *desktopApp) checkAppUpdateInteractive() {
	if d == nil || d.svc == nil || d.quitting.Load() {
		return
	}
	if !d.checkingAppUpdate.CompareAndSwap(false, true) {
		return
	}
	defer d.checkingAppUpdate.Store(false)

	done, ok := d.beginAction()
	if !ok {
		return
	}
	defer done()

	ctx, cancel := context.WithTimeout(d.baseContext(), 25*time.Second)
	defer cancel()

	info, err := d.svc.CheckAppUpdate(ctx, true)
	if err != nil {
		if !d.quitting.Load() {
			log.Printf("[glash-desktop] 检查应用更新失败: %v", err)
			notifyDesktop(notifyCategoryApp, "检查更新失败", err.Error())
		}
		return
	}
	if d.quitting.Load() {
		return
	}

	if !info.UpdateAvailable {
		ver := info.CurrentVersion
		if ver == "" {
			ver = desktopVersion
		}
		notifyDesktop(notifyCategoryApp, "Glash 已是最新版本", fmt.Sprintf("当前版本 %s 已是最新", ver))
		return
	}

	body := fmt.Sprintf("当前 %s → 最新 %s，请在控制台「设置 → 维护与更新」一键下载安装", info.CurrentVersion, info.LatestVersion)
	if info.AssetName != "" {
		body = fmt.Sprintf("新版本 %s (%s) 已就绪，请在「设置 → 维护与更新」一键下载安装", info.LatestVersion, info.AssetName)
	}
	notifyDesktop(notifyCategoryApp, "发现 Glash 新版本 "+info.LatestVersion, body)
	mygo.RunOnMain(func() {
		if !d.quitting.Load() {
			d.showMainWindow()
		}
	})
}

package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/0c-biggo/0c-ime/internal/settings"
	"github.com/0c-biggo/0c-ime/internal/update"
	"github.com/0c-biggo/0c-ime/internal/userlock"
)

// 第一次安裝時把官方版的個人資料複製一份給 0cj，之後兩邊各自更新（platforms/macos/independent-app.md）。
// 邏輯不分平台，只有 macOS 的安裝流程呼叫它。

// officialDataFiles：設定、學過的選字、自訂詞與片語。引擎以暫存檔改名存這三個檔，沒有另外的日誌檔。
var officialDataFiles = []string{settings.FileName, update.UserStore, update.VocabStore}

const (
	officialDataDone = "official-data-imported" // 有這個檔就不再複製，清掉學習紀錄後重裝也不會把舊資料帶回來
	officialDataTemp = ".official-data.tmp"     // 複製中；中斷就整個丟掉
	officialDataNext = ".official-data.ready"   // 全部複製完、正在放進定位；中斷後接著放
)

// copyOfficialData 把 source 的個人資料複製到 dest。dest 已有任何一個個人資料檔時不複製；
// stopOld 請官方版的引擎存檔退出。任何失敗都只寫到 out，下一次安裝再試。
func copyOfficialData(out io.Writer, source, dest string, stopOld func() error) {
	copied, err := importOfficialData(source, dest, stopOld)
	switch {
	case errors.Is(err, errHasPersonalData):
		fmt.Fprintln(out, "0cj 已有個人資料，沒有從官方版複製。")
	case err != nil:
		fmt.Fprintf(out, "這次沒有複製官方版的個人資料（%v）。官方版的檔案沒有改動。要再試一次：先完成官方版正在組的字，"+
			"並在用 0cj 打字或改設定之前重新執行安裝。\n", err)
	case len(copied) > 0:
		fmt.Fprintf(out, "已從官方版複製個人資料：%s。之後兩邊各自更新，不會同步。\n", strings.Join(copied, "、"))
	}
}

var errHasPersonalData = errors.New("已有個人資料")

func importOfficialData(source, dest string, stopOld func() error) ([]string, error) {
	if info, err := os.Lstat(dest); err == nil && !info.IsDir() {
		return nil, fmt.Errorf("%s 不是資料夾", dest)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if _, err := os.Lstat(filepath.Join(dest, officialDataDone)); !errors.Is(err, fs.ErrNotExist) {
		return nil, err // 已經處理過（err 為 nil），或無法確認
	}
	next := filepath.Join(dest, officialDataNext)
	if _, err := os.Lstat(next); err == nil {
		return publishOfficialData(next, dest)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	info, err := os.Lstat(source)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, markOfficialData(dest)
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s 不是資料夾（不跟隨連結）", source)
	}
	mine, err := presentDataFiles(dest)
	if err != nil {
		return nil, err
	}
	if len(mine) > 0 {
		theirs, err := presentDataFiles(source)
		if err == nil {
			err = markOfficialData(dest)
		}
		if err == nil && len(theirs) > 0 {
			err = errHasPersonalData
		}
		return nil, err
	}
	if err := stopOld(); err != nil {
		return nil, fmt.Errorf("官方版的引擎沒有存檔退出：%w", err)
	}
	// 沒有端點但鎖還被拿著：引擎正在啟動或收尾，檔案可能還沒寫完。
	if userlock.Held(source) {
		return nil, errors.New("官方版的引擎仍在使用個人資料")
	}
	// 引擎退出時才會第一次寫出某些檔，所以要在它退出之後才列。
	theirs, err := presentDataFiles(source)
	if err != nil {
		return nil, err
	}
	if len(theirs) == 0 {
		return nil, markOfficialData(dest)
	}
	temp := filepath.Join(dest, officialDataTemp)
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return nil, err
	}
	if err := os.RemoveAll(temp); err != nil {
		return nil, err
	}
	if err := os.Mkdir(temp, 0o700); err != nil {
		return nil, err
	}
	defer os.RemoveAll(temp) // 改名成功後這裡沒有東西
	for _, name := range theirs {
		if err := copyRegularFile(filepath.Join(source, name), filepath.Join(temp, name)); err != nil {
			return nil, err
		}
	}
	if err := os.Rename(temp, next); err != nil {
		return nil, err
	}
	return publishOfficialData(next, dest)
}

// publishOfficialData 把備妥的檔案放進 dest。用硬連結：目的檔已存在就保留它，不覆寫。
func publishOfficialData(next, dest string) ([]string, error) {
	ready, err := presentDataFiles(next)
	if err != nil {
		return nil, err
	}
	var copied []string
	for _, name := range ready {
		err := os.Link(filepath.Join(next, name), filepath.Join(dest, name))
		if err == nil {
			copied = append(copied, name)
		} else if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	if err := markOfficialData(dest); err != nil {
		return nil, err
	}
	return copied, os.RemoveAll(next)
}

// presentDataFiles 列出 dir 裡有哪些個人資料檔；連結也算有。
func presentDataFiles(dir string) ([]string, error) {
	var names []string
	for _, name := range officialDataFiles {
		_, err := os.Lstat(filepath.Join(dir, name))
		if err == nil {
			names = append(names, name)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	return names, nil
}

func markOfficialData(dest string) error {
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dest, officialDataDone), nil, 0o600)
}

// copyRegularFile 只複製一般檔案，不跟隨連結；新檔權限 0600，寫到磁碟才算完成。
func copyRegularFile(from, to string) error {
	before, err := os.Lstat(from)
	if err != nil {
		return err
	}
	if !before.Mode().IsRegular() {
		return fmt.Errorf("%s 不是一般檔案（不跟隨連結）", from)
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	if opened, err := in.Stat(); err != nil || !os.SameFile(before, opened) {
		return fmt.Errorf("%s 在複製時被換掉", from)
	}
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	return errors.Join(err, out.Close())
}

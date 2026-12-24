package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/0c-biggo/0c-ime/core/personal"
	"github.com/0c-biggo/0c-ime/core/vocab"
	"github.com/0c-biggo/0c-ime/internal/settings"
	"github.com/0c-biggo/0c-ime/internal/update"
	"github.com/0c-biggo/0c-ime/internal/userlock"
)

// 第一次安裝時把官方版的個人資料複製一份給 0cj，之後兩邊各自更新（platforms/macos/independent-app.md）。
// 邏輯不分平台，只有 macOS 的安裝流程呼叫它。

// officialDataFiles：設定、學過的選字、自訂詞與片語。引擎以暫存檔改名存這三個檔，沒有另外的日誌檔。
var officialDataFiles = []string{settings.FileName, update.UserStore, update.VocabStore}

const (
	officialDataDone = "official-data-imported" // 有這個檔就不再複製，清掉學習紀錄後重裝也不會把舊資料帶回來；內容是複製過來的檔名
	officialDataTemp = ".official-data.tmp"     // 複製中；中斷就整個丟掉
	officialDataNext = ".official-data.ready"   // 全部複製完、正在放進定位；中斷後接著放
)

// handOverMacData 是安裝時動到 0cj 資料目錄的順序：0cj 自己的引擎退出後先複製官方版的資料，
// 之後才輪到會寫設定檔的 keepShift（先寫的話，複製會因為已有 settings.json 而永遠跳過）。
func handOverMacData(drain func() error, copyData, keepShift func()) error {
	if err := drain(); err != nil {
		return err
	}
	copyData()
	keepShift()
	return nil
}

// keepToggleKeyUnlessImported 是 keepRightShift 寫入的部分（#167）。還沒複製成功時不寫，否則下次安裝
// 會因為已有 settings.json 而不再複製；settings.json 是從官方版複製來的也不寫，沒有 toggle_key 就是
// 使用者在官方版用的預設值。
func keepToggleKeyUnlessImported(base, path string) (bool, error) {
	imported, err := os.ReadFile(filepath.Join(base, officialDataDone))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil || slices.Contains(strings.Split(string(imported), "\n"), settings.FileName) {
		return false, err
	}
	return settings.KeepToggleKey(path, settings.ToggleRight)
}

// copyOfficialData 把 source 的個人資料複製到 dest。dest 已有任何一個個人資料檔時不複製；
// stopOld 請官方版的引擎存檔退出。任何失敗都只寫到 out，下一次安裝再試。
func copyOfficialData(out io.Writer, source, dest string, stopOld func() error) {
	result, err := importOfficialData(source, dest, stopOld)
	switch {
	case errors.Is(err, errHasPersonalData):
		fmt.Fprintln(out, "0cj 已有個人資料，沒有從官方版複製。")
	case errors.Is(err, errNewerData):
		fmt.Fprintf(out, "這次沒有複製官方版的個人資料（%v）。官方版的檔案沒有改動。要再試一次：改用支援這個格式的 0cj，"+
			"並在用 0cj 打字或改設定之前重新執行安裝。\n", err)
	case errors.Is(err, errWrongType):
		fmt.Fprintf(out, "這次沒有複製官方版的個人資料（%v）。官方版的檔案沒有改動。要再試一次：把這個路徑換成實際的檔案或資料夾（不是連結），"+
			"並在用 0cj 打字或改設定之前重新執行安裝。\n", err)
	case err != nil:
		fmt.Fprintf(out, "這次沒有複製官方版的個人資料（%v）。官方版的檔案沒有改動。要再試一次：先完成官方版正在組的字，"+
			"並在用 0cj 打字或改設定之前重新執行安裝。\n", err)
	default:
		if len(result.copied) > 0 {
			fmt.Fprintf(out, "已從官方版複製個人資料：%s。之後兩邊各自更新，不會同步。\n", strings.Join(result.copied, "、"))
		}
		if len(result.kept) > 0 {
			fmt.Fprintf(out, "0cj 已有自己的 %s，保留不變，沒有複製官方版的這些檔案。\n", strings.Join(result.kept, "、"))
		}
	}
}

var (
	errHasPersonalData = errors.New("已有個人資料")
	errNewerData       = errors.New("官方版的個人資料是本版讀不懂的較新格式")
	errWrongType       = errors.New("不跟隨連結")
	removeStaged       = os.RemoveAll // 測試用來模擬清理失敗
)

type officialImport struct {
	copied []string // 從官方版放進 dest 的檔
	kept   []string // 接著上次放的時候，0cj 已有自己的而沒有放的檔
}

func importOfficialData(source, dest string, stopOld func() error) (none officialImport, _ error) {
	if info, err := os.Lstat(dest); err == nil && !info.IsDir() {
		return none, fmt.Errorf("%s 不是資料夾（%w）", dest, errWrongType)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return none, err
	}
	if _, err := os.Lstat(filepath.Join(dest, officialDataDone)); !errors.Is(err, fs.ErrNotExist) {
		return none, err // 已經處理過（err 為 nil），或無法確認
	}
	next := filepath.Join(dest, officialDataNext)
	if _, err := os.Lstat(next); err == nil {
		lock, err := lockDataDir(dest)
		if err != nil {
			return none, err
		}
		defer lock.Release()
		if err := checkDataFormats(next); err != nil {
			return none, err
		}
		return publishOfficialData(next, dest)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return none, err
	}
	info, err := os.Lstat(source)
	if errors.Is(err, fs.ErrNotExist) {
		return none, markOfficialData(dest)
	}
	if err != nil {
		return none, err
	}
	if !info.IsDir() {
		return none, fmt.Errorf("%s 不是資料夾（%w）", source, errWrongType)
	}
	mine, err := presentDataFiles(dest)
	if err != nil {
		return none, err
	}
	if len(mine) > 0 {
		return none, skipOfficialData(source, dest) // 不必為此停官方版的引擎
	}
	if err := stopOld(); err != nil {
		return none, fmt.Errorf("官方版的引擎沒有存檔退出：%w", err)
	}
	// 沒有端點但鎖還被拿著：引擎正在啟動或收尾，檔案可能還沒寫完。
	if userlock.Held(source) {
		return none, errors.New("官方版的引擎仍在使用個人資料")
	}
	// 0cj 的引擎可能被下一個按鍵叫起來：從確認沒有資料到放好為止都拿著寫入者鎖。
	lock, err := lockDataDir(dest)
	if err != nil {
		return none, err
	}
	defer lock.Release()
	mine, err = presentDataFiles(dest)
	if err != nil {
		return none, err
	}
	if len(mine) > 0 {
		return none, skipOfficialData(source, dest)
	}
	// 引擎退出時才會第一次寫出某些檔，所以要在它退出之後才列。
	theirs, err := presentDataFiles(source)
	if err != nil {
		return none, err
	}
	if len(theirs) == 0 {
		return none, markOfficialData(dest)
	}
	temp := filepath.Join(dest, officialDataTemp)
	if err := os.RemoveAll(temp); err != nil {
		return none, err
	}
	if err := os.Mkdir(temp, 0o700); err != nil {
		return none, err
	}
	defer os.RemoveAll(temp) // 改名成功後這裡沒有東西
	for _, name := range theirs {
		if err := copyRegularFile(filepath.Join(source, name), filepath.Join(temp, name)); err != nil {
			return none, err
		}
	}
	if err := checkDataFormats(temp); err != nil {
		return none, err
	}
	if err := os.Rename(temp, next); err != nil {
		return none, err
	}
	return publishOfficialData(next, dest)
}

// skipOfficialData 記下 dest 已有自己的資料；官方版有資料可複製時回 errHasPersonalData。
func skipOfficialData(source, dest string) error {
	theirs, err := presentDataFiles(source)
	if err != nil {
		return err
	}
	if err := markOfficialData(dest); err != nil {
		return err
	}
	if len(theirs) > 0 {
		return errHasPersonalData
	}
	return nil
}

// lockDataDir 取得 dir 的寫入者鎖。檔案系統不支援鎖時回 nil 鎖照常進行（同 removeUserStore）。
func lockDataDir(dir string) (*userlock.Lock, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	lock, err := userlock.TryLock(dir)
	if errors.Is(err, userlock.ErrBusy) {
		return nil, errors.New("0cj 的引擎正在使用個人資料")
	}
	return lock, nil
}

// checkDataFormats 拒絕比本版新的格式。整個壞掉、讀不出版本的檔照樣複製。
// 只讀 dir 裡已經複製好的一般檔案。
func checkDataFormats(dir string) error {
	names, err := presentDataFiles(dir)
	if err != nil {
		return err
	}
	for _, name := range names {
		path := filepath.Join(dir, name)
		newer := false
		if name == settings.FileName {
			report, _ := settings.Read(path)
			newer = report.ReadOnly
		} else {
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			var header struct{ Format int } // user.json 是 "Format"，vocab.json 是 "format"
			_ = json.Unmarshal(b, &header)
			newest := personal.StoreFormat
			if name == update.VocabStore {
				newest = vocab.Format
			}
			newer = header.Format > newest
		}
		if newer {
			return fmt.Errorf("%w：%s", errNewerData, name)
		}
	}
	return nil
}

// publishOfficialData 把備妥的檔案放進 dest。用硬連結：目的檔已存在就保留它，不覆寫。
// 呼叫端拿著 dest 的寫入者鎖。
func publishOfficialData(next, dest string) (result officialImport, _ error) {
	ready, err := presentDataFiles(next)
	if err != nil {
		return result, err
	}
	for _, name := range ready {
		from, to := filepath.Join(next, name), filepath.Join(dest, name)
		err := os.Link(from, to)
		switch {
		case err == nil || errors.Is(err, fs.ErrExist) && samePublished(from, to): // 同一個檔：上次中斷前就放好的
			result.copied = append(result.copied, name)
		case errors.Is(err, fs.ErrExist):
			result.kept = append(result.kept, name)
		default:
			return officialImport{}, err
		}
	}
	if err := markOfficialData(dest, result.copied...); err != nil {
		return officialImport{}, err
	}
	_ = removeStaged(next) // 記號已寫下，清不掉只是多留一份，不算複製失敗
	return result, nil
}

func samePublished(a, b string) bool {
	x, errX := os.Lstat(a)
	y, errY := os.Lstat(b)
	return errX == nil && errY == nil && os.SameFile(x, y)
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

func markOfficialData(dest string, copied ...string) error {
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dest, officialDataDone), []byte(strings.Join(copied, "\n")), 0o600)
}

// copyRegularFile 只複製一般檔案，不跟隨連結；新檔權限 0600，寫到磁碟才算完成。
func copyRegularFile(from, to string) error {
	before, err := os.Lstat(from)
	if err != nil {
		return err
	}
	if !before.Mode().IsRegular() {
		return fmt.Errorf("%s 不是一般檔案（%w）", from, errWrongType)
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

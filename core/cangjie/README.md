# 倉頡三代碼表

鍵盤排列「倉頡三代」（`keyboard_layout` 設為 `cangjie`）用的碼表，取自 [倉頡三代補完計劃（Cangjie3-Plus）](https://github.com/Arthurmcarthur/Cangjie3-Plus)
commit `26a3e71f6328ab3aa0505304803bb8d8092ee785`（2026-09-10）的 `cj3-30000.txt`，MIT，授權全文在 `LICENSE`。
來源登錄在 [data/sources/ledger.tsv](../../data/sources/ledger.tsv) 的 `cangjie3-plus`；第三方元件聲明由 `scripts/collect_notices.py` 附上。

| 檔案 | 來源 | sha256 |
|---|---|---|
| `cj3.tsv` | 由上游 `cj3-30000.txt`（sha256 `0473363b09e1e58d686ef07bb5e3d3bd204fe85e7c200250d0af87032095fcec`）以 `scripts/cangjie_table.go` 產生 | `3ba1a825a0990ab5310fbed6e6004b1be68c5a30bcae7b6913ff73783443f6ba` |
| `LICENSE` | 上游 `LICENSE`（換行改成 LF） | `4a8820e0f68cc6fa95586fd211172cc20d6de23a5e44fb451ed67563444f8461` |

- 收錄的字與碼跟上游完全相同（33,675 筆：中日韓統一表意文字基本區、擴充 A，以及 z 開頭的符號）；只把同一個碼的字依 `data/lm/unigram.tsv` 的單字頻率重排，常用字在前，頻率相同時保留上游順序。
- 不用 Unicode Unihan 的 `kCangjie`：它混了第三代與第五代的碼，也有錯（Unicode L2/25-216）。
- Go 版核心以 `go:embed` 編入（`core/cangjie`）；C 版核心在建置時用 Makefile 由同一個檔案產生 `cangjie.inc`，兩邊查到的字與順序相同。不放進資料包，跟著外殼更新帶到各平台。

## 換版本

1. 從上游取新的 `cj3-30000.txt`，執行 `go run scripts/cangjie_table.go <cj3-30000.txt> > core/cangjie/cj3.tsv`。
2. 更新上表的 commit 與雜湊、`ledger.tsv` 的版本，再跑 `go test ./core/cangjie ./core/session` 與 `make test-native`。

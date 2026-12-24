# 倉頡三代碼表

鍵盤排列「倉頡三代」查字用的碼表，取自[倉頡三代補完計劃（Cangjie3-Plus）](https://github.com/Arthurmcarthur/Cangjie3-Plus) commit `26a3e71f6328ab3aa0505304803bb8d8092ee785` 的 `cj3-30000.txt`。授權是 MIT，全文在 `LICENSE`，來源登錄在[來源帳本](../../data/sources/ledger.tsv)的 `cangjie3-plus`。

| 檔案 | 來源 | sha256 |
|---|---|---|
| `cj3.tsv` | 由上游 `cj3-30000.txt`（`0473363b09e1e58d686ef07bb5e3d3bd204fe85e7c200250d0af87032095fcec`）以 [cangjie_table.go](../../scripts/cangjie_table.go) 產生 | `457f15725cd46b6ad0d3117753b22abc5ebcfae46ad69bf3209ff24da0e290f2` |
| `LICENSE` | 上游 `LICENSE`，換行改成 LF | `4a8820e0f68cc6fa95586fd211172cc20d6de23a5e44fb451ed67563444f8461` |

- 共 30,364 個碼、33,675 筆，包含中日韓統一表意文字基本區、擴充 A、少數相容字，以及標點與符號（多半是 yyy、z 開頭）。字與碼跟上游相同，只把同一個碼的字依 `data/lm/unigram.tsv` 的單字頻率重排，頻率相同時保留上游順序。
- 語料裡出現不到 10 次的漢字多一欄 `r`，倉頡鍵盤先不列這些字。標準與行為見 [rare-filter.md](rare-filter.md)。
- 打錯碼時猜字的規則與量測見[規格](typo-guess.md)。
- 不採用 Unicode Unihan 的 `kCangjie`：它混用第三代與第五代的碼（Unicode L2/25-216）。

更新時下載新的 `cj3-30000.txt`，在專案根目錄執行下列指令，再改上表的 commit、雜湊與來源帳本的版本。

```sh
go run scripts/cangjie_table.go cj3-30000.txt > core/cangjie/cj3.tsv
```

依前文選字在一般文字上的效果與重跑方法見[評測記錄](evaluation.md)。

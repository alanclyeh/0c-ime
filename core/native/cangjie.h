#ifndef ZC_CANGJIE_H
#define ZC_CANGJIE_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

// 倉頡三代碼表，同 Go 的 core/cangjie。建置時由 core/cangjie/cj3.tsv 產生 cangjie.inc 編入。
enum { ZC_CANGJIE_CODE=5, ZC_CANGJIE_TEXT=3*ZC_CANGJIE_CODE+1 };

// 回傳碼的字數，first 是第一個字在碼表的位置，常用的在前。沒有這個碼時回傳 0。
size_t zc_cangjie_lookup(const char *code, size_t *first);
const char *zc_cangjie_char(size_t i);
const char *zc_cangjie_code(size_t i);
// 罕用字：語料裡幾乎沒出現過的漢字，標準見 core/cangjie/rare-filter.md。
bool zc_cangjie_rare(size_t i);
// code 含萬用字元 *，代表零到多個字根。
bool zc_cangjie_wild(const char *code);
// 符合 pattern 的字在碼表的位置，順序與去重同 Go 的 cangjie.Match。rows 由呼叫者釋放，沒有字時是 NULL。
// 記憶體不足時回傳 false。
bool zc_cangjie_match(const char *pattern, uint16_t **rows, size_t *count);
// 改一鍵就能打出的字在碼表的位置與手誤的分數，分數與順序同 Go 的 cangjie.Near。
typedef struct { uint16_t row; double slip; } zc_cangjie_guess;
#define ZC_CANGJIE_SLIP_EXTRA (-1.0) // 多按一鍵，也是不收的鍵的分數
// keys 是照打的字母，不含萬用字元。guesses 由呼叫者釋放，沒有字時是 NULL。記憶體不足時回傳 false。
bool zc_cangjie_near(const char *keys, zc_cangjie_guess **guesses, size_t *count);
// 碼本身有字，或再打下去還可能有字。可以含萬用字元。
bool zc_cangjie_viable(const char *code);
// 字 text 的所有碼在碼表的位置，順序同 Go 的 cangjie.CodesOf。回傳個數，碼表沒有這個字時是 0。
enum { ZC_CANGJIE_CODES=8 };
size_t zc_cangjie_codes(const char *text, size_t rows[ZC_CANGJIE_CODES]);
// 把最多 ZC_CANGJIE_CODE 個小寫字母或萬用字元換成字根。
void zc_cangjie_radicals(const char *code, char out[ZC_CANGJIE_TEXT]);

#endif

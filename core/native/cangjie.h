#ifndef ZC_CANGJIE_H
#define ZC_CANGJIE_H

#include <stdbool.h>
#include <stddef.h>

// 倉頡三代碼表，同 Go 的 core/cangjie。建置時由 core/cangjie/cj3.tsv 產生 cangjie.inc 編入。
enum { ZC_CANGJIE_CODE=5, ZC_CANGJIE_TEXT=3*ZC_CANGJIE_CODE+1 };

// 回傳碼的字數，first 是第一個字在碼表的位置，常用的在前。沒有這個碼時回傳 0。
size_t zc_cangjie_lookup(const char *code, size_t *first);
const char *zc_cangjie_char(size_t i);
// 碼本身有字，或再打下去還可能有字。
bool zc_cangjie_viable(const char *code);
// 把最多 ZC_CANGJIE_CODE 個小寫字母換成字根。
void zc_cangjie_radicals(const char *code, char out[ZC_CANGJIE_TEXT]);

#endif

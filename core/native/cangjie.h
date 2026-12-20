#ifndef ZC_CANGJIE_H
#define ZC_CANGJIE_H

#include <stdbool.h>
#include <stddef.h>

// 倉頡三代碼表：core/cangjie/cj3.tsv，建置時由 Makefile 轉成 cangjie.inc 編進引擎（同 Go 的 core/cangjie）。
enum { ZC_CANGJIE_MAX=5, ZC_CANGJIE_RADICALS=ZC_CANGJIE_MAX*3+1 };

// 回傳碼的字（UTF-8 連寫，常用的在前），沒有這個碼時回傳 NULL。
const char *zc_cangjie_lookup(const char *code);
// 回報是否有任何碼以 prefix 開頭（含 prefix 本身）。
bool zc_cangjie_prefix(const char *prefix);
// 萬用字元 * 代表零到多個字根（同 Go 的 cangjie.Wildcard）。pattern 是 1 到 ZC_CANGJIE_MAX 個小寫字母或 *、至少一個 *。
bool zc_cangjie_pattern(const char *pattern);
// 符合 pattern 的字（UTF-8 連寫，順序同 Go 的 cangjie.Match），由呼叫者 free；沒有字、只有 * 或記憶體不足時回傳 NULL。
char *zc_cangjie_match(const char *pattern);
// 回報 pattern（可以不含 *）再打下去還可能有字。
bool zc_cangjie_viable(const char *pattern);
// 字 ch 最短的碼（同長時依位元組順序第一個），沒有這個字時回傳 NULL。
const char *zc_cangjie_code_of(const char *ch);
// 碼的字根（日月金木水火土竹戈十大中一弓人心手口尸廿山女田難卜重，* 是＊），out 至少 ZC_CANGJIE_RADICALS bytes。
void zc_cangjie_radicals(const char *code, char out[ZC_CANGJIE_RADICALS]);
// chars 裡的字數與第 i 個字（out 至少 5 bytes）。
size_t zc_cangjie_count(const char *chars);
bool zc_cangjie_char(const char *chars, size_t i, char out[5]);

#endif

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
// 碼的字根（日月金木水火土竹戈十大中一弓人心手口尸廿山女田難卜重），out 至少 ZC_CANGJIE_RADICALS bytes。
void zc_cangjie_radicals(const char *code, char out[ZC_CANGJIE_RADICALS]);
// chars 裡的字數與第 i 個字（out 至少 5 bytes）。
size_t zc_cangjie_count(const char *chars);
bool zc_cangjie_char(const char *chars, size_t i, char out[5]);

#endif

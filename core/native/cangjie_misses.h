#ifndef ZC_CANGJIE_MISSES_H
#define ZC_CANGJIE_MISSES_H

#include "cangjie.h"
#include "personal.h"

// 常打錯的倉頡字，同 Go 的 core/personal/cangjie_misses.go。只供使用者查看，不影響候選與排序。
// 以字為鍵存在個人資料，word 借用至下一次變更個人資料。
typedef struct {
    int64_t updated; // 上次打錯的 Unix 秒
    uint32_t count;  // 打錯次數
    uint32_t right;  // 上次打錯後連續打對的次數
    char code[ZC_CANGJIE_CODE+1], typed[ZC_CANGJIE_CODE+2]; // typed 可多一個被拒收的鍵
} zc_cangjie_miss;
typedef struct { const char *word; zc_cangjie_miss miss; } zc_cangjie_missed_word;

// 選了 word 才知道正確的碼是 code，原本打的是 typed。
bool zc_cangjie_missed(zc_personal *p, const char *word, const char *code, const char *typed);
// 直接用正確的碼打出 word。不在清單上的字不留紀錄。
bool zc_cangjie_typed(zc_personal *p, const char *word);
// 次數多的在前，再來是最近打錯的。陣列由呼叫端 free，沒有字時是 NULL。
bool zc_cangjie_missed_list(const zc_personal *p, zc_cangjie_missed_word **out, size_t *count);
bool zc_cangjie_forget(zc_personal *p, const char *const *words, size_t count, bool *changed);

#endif

#include "cangjie.h"
#include <string.h>

// 每列一個字，依碼的位元組順序排列（Go 的 core/cangjie 讀檔時檢查）。固定長度的欄位不含指標，
// 載入時不必重定位，沒用到倉頡就不佔私有記憶體。
static const struct { char code[ZC_CANGJIE_CODE+1], text[5]; } table[]={
#include "cangjie.inc"
};
enum { ROWS=sizeof(table)/sizeof(*table) };

static size_t search(const char *code) {
    size_t lo=0, hi=ROWS;
    while (lo<hi) {
        size_t mid=lo+(hi-lo)/2;
        if (strcmp(table[mid].code,code)<0) lo=mid+1;
        else hi=mid;
    }
    return lo;
}

size_t zc_cangjie_lookup(const char *code, size_t *first) {
    size_t i=*first=search(code);
    while (i<ROWS && !strcmp(table[i].code,code)) ++i;
    return i-*first;
}

const char *zc_cangjie_char(size_t i) { return table[i].text; }

bool zc_cangjie_viable(const char *code) {
    size_t i=search(code);
    return *code && i<ROWS && !strncmp(table[i].code,code,strlen(code));
}

void zc_cangjie_radicals(const char *code, char out[ZC_CANGJIE_TEXT]) {
    static const char radicals[]="日月金木水火土竹戈十大中一弓人心手口尸廿山女田難卜重";
    size_t n=0;
    for (; *code; ++code, n+=3) memcpy(out+n,radicals+3*(*code-'a'),3);
    out[n]=0;
}

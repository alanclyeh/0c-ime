#include "cangjie.h"
#include "scalar.h"
#include <stdlib.h>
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
const char *zc_cangjie_code(size_t i) { return table[i].code; }

bool zc_cangjie_wild(const char *code) { return strchr(code,'*')!=NULL; }

static bool matches(const char *pattern, const char *code) {
    if (*pattern=='*') return matches(pattern+1,code) || (*code && matches(pattern,code+1));
    return *pattern==*code && (!*code || matches(pattern+1,code+1));
}

// 從 i 起下一個符合的位置，沒有時回傳 ROWS。只看開頭與萬用字元前的字根相同的碼，所以 i 由 first_match 開始。
static size_t next_match(const char *pattern, size_t i) {
    size_t n=strcspn(pattern,"*");
    for (; i<ROWS && !strncmp(table[i].code,pattern,n); ++i) if (matches(pattern,table[i].code)) return i;
    return ROWS;
}

static size_t first_match(const char *pattern) {
    char prefix[ZC_CANGJIE_CODE+1]={0};
    memcpy(prefix,pattern,strcspn(pattern,"*"));
    return next_match(pattern,search(prefix));
}

// 碼短的在前，少用的擴充 A（U+3400 到 U+4DBF）在最後。
static size_t rank(size_t i) {
    const char *text=table[i].text;
    return strlen(table[i].code)+(strcmp(text,"㐀")>=0 && strcmp(text,"䶿")<=0 ? ZC_CANGJIE_CODE : 0);
}

bool zc_cangjie_match(const char *pattern, uint16_t **rows, size_t *count) {
    _Static_assert(ROWS<=UINT16_MAX,"cangjie rows");
    *rows=NULL;
    *count=0;
    size_t first=first_match(pattern), hits=0;
    if (strspn(pattern,"*")==strlen(pattern) || first==ROWS) return true;
    for (size_t i=first; i<ROWS; i=next_match(pattern,i+1)) ++hits;
    uint16_t *found=malloc(2*hits*sizeof(*found));
    uint8_t *seen=calloc(0x110000/8,1);
    if (!found || !seen) { free(found); free(seen); return false; }
    uint16_t *out=found+hits;
    for (size_t i=first, n=0; i<ROWS; i=next_match(pattern,i+1)) found[n++]=(uint16_t)i;
    for (size_t r=1; r<=2*ZC_CANGJIE_CODE; ++r)
        for (size_t j=0; j<hits; ++j) {
            const char *text=table[found[j]].text;
            uint32_t scalar;
            if (rank(found[j])!=r || !zc_next_scalar(&text,text+strlen(text),&scalar)) continue;
            uint8_t bit=(uint8_t)(1<<(scalar&7));
            if (seen[scalar>>3]&bit) continue;
            seen[scalar>>3]|=bit;
            out[(*count)++]=found[j];
        }
    free(seen);
    memmove(found,out,*count*sizeof(*found));
    *rows=found;
    return true;
}

bool zc_cangjie_viable(const char *code) {
    if (zc_cangjie_wild(code)) {
        size_t n=strlen(code);
        char longer[ZC_CANGJIE_CODE+1]={0};
        if (n>ZC_CANGJIE_CODE || strstr(code,"**")) return false;
        memcpy(longer,code,n);
        if (n<ZC_CANGJIE_CODE && code[n-1]!='*') longer[n]='*';
        return first_match(longer)<ROWS;
    }
    size_t i=search(code);
    return *code && i<ROWS && !strncmp(table[i].code,code,strlen(code));
}

// 好打的在前：難字鍵 x 開頭的排最後，再來短的在前。
static size_t code_rank(size_t i) {
    return strlen(table[i].code)+(*table[i].code=='x' ? ZC_CANGJIE_CODE : 0);
}

size_t zc_cangjie_codes(const char *text, size_t rows[ZC_CANGJIE_CODES]) {
    char key[sizeof(table[0].text)]={0}; // 補滿 0，整欄一起比，查碼時同音字多也不會慢
    size_t n=0, bytes=strlen(text);
    if (bytes>=sizeof(key)) return 0;
    memcpy(key,text,bytes);
    for (size_t i=0; i<ROWS && n<ZC_CANGJIE_CODES; ++i) {
        if (memcmp(table[i].text,key,sizeof(key))) continue;
        size_t at=n++;
        for (; at && code_rank(rows[at-1])>code_rank(i); --at) rows[at]=rows[at-1];
        rows[at]=i;
    }
    return n;
}

void zc_cangjie_radicals(const char *code, char out[ZC_CANGJIE_TEXT]) {
    static const char radicals[]="日月金木水火土竹戈十大中一弓人心手口尸廿山女田難卜重";
    size_t n=0;
    for (; *code; ++code, n+=3) memcpy(out+n,*code=='*' ? "＊" : radicals+3*(*code-'a'),3);
    out[n]=0;
}

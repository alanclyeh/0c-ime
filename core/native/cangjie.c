#include "cangjie.h"
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef struct { const char *code, *chars; } row;
// 依碼的位元組順序排列（產生器與 Go 的 sort.Strings 相同），每列是 {"碼","字"}。
static const row rows[] = {
#include "cangjie.inc"
};
enum { ROWS=sizeof(rows)/sizeof(*rows) };

static size_t lower_bound(const char *code) {
    size_t lo=0, hi=ROWS;
    while (lo<hi) {
        size_t mid=lo+(hi-lo)/2;
        if (strcmp(rows[mid].code,code)<0) lo=mid+1;
        else hi=mid;
    }
    return lo;
}

static bool valid(const char *code) {
    size_t n=code ? strlen(code) : 0;
    if (!n || n>ZC_CANGJIE_MAX) return false;
    for (size_t i=0; i<n; ++i) if (code[i]<'a' || code[i]>'z') return false;
    return true;
}

const char *zc_cangjie_lookup(const char *code) {
    if (!valid(code)) return NULL;
    size_t i=lower_bound(code);
    return i<ROWS && !strcmp(rows[i].code,code) ? rows[i].chars : NULL;
}

bool zc_cangjie_prefix(const char *prefix) {
    if (!valid(prefix)) return false;
    size_t i=lower_bound(prefix);
    return i<ROWS && !strncmp(rows[i].code,prefix,strlen(prefix));
}

void zc_cangjie_radicals(const char *code, char out[ZC_CANGJIE_RADICALS]) {
    static const char names[26][4]={"日","月","金","木","水","火","土","竹","戈","十","大","中","一",
                                    "弓","人","心","手","口","尸","廿","山","女","田","難","卜","重"};
    size_t n=0;
    for (; code && *code && n+3<ZC_CANGJIE_RADICALS; ++code)
        if (*code>='a' && *code<='z') { memcpy(out+n,names[*code-'a'],3); n+=3; }
        else if (*code=='*') { memcpy(out+n,"＊",3); n+=3; }
    out[n]=0;
}

size_t zc_cangjie_count(const char *chars) {
    size_t n=0;
    for (; chars && *chars; ++chars) n+=((unsigned char)*chars&0xC0)!=0x80;
    return n;
}

bool zc_cangjie_char(const char *chars, size_t i, char out[5]) {
    for (; chars && *chars; ++chars) {
        if (((unsigned char)*chars&0xC0)==0x80 || i--) continue;
        size_t n=1;
        while (n<4 && ((unsigned char)chars[n]&0xC0)==0x80) ++n;
        memcpy(out,chars,n);
        out[n]=0;
        return true;
    }
    return false;
}

bool zc_cangjie_pattern(const char *pattern) {
    size_t n=pattern ? strlen(pattern) : 0;
    if (!n || n>ZC_CANGJIE_MAX || !strchr(pattern,'*')) return false;
    for (size_t i=0; i<n; ++i) if (pattern[i]!='*' && (pattern[i]<'a' || pattern[i]>'z')) return false;
    return true;
}

// * 代表零到多個字母。
static bool match(const char *pattern, const char *code) {
    if (!*pattern) return !*code;
    if (*pattern=='*') {
        for (;; ++code) {
            if (match(pattern+1,code)) return true;
            if (!*code) return false;
        }
    }
    return *code==*pattern && match(pattern+1,code+1);
}

static uint32_t decode(const char *p, size_t *n) {
    unsigned char c=(unsigned char)*p;
    *n=c<0x80 ? 1 : c<0xE0 ? 2 : c<0xF0 ? 3 : 4;
    uint32_t r=*n==1 ? c : c&(0x7F>>*n);
    for (size_t i=1; i<*n; ++i) r=r<<6|((unsigned char)p[i]&0x3F);
    return r;
}

// 依（碼長、碼）的順序（同 Go 的 byLength）把符合 pattern 的字接在 out 後面；rare 選擴充 A 或其他字，seen 去重。
static size_t collect(const char *pattern, bool rare, uint8_t *seen, char *out, size_t n) {
    for (size_t len=1; len<=ZC_CANGJIE_MAX; ++len)
        for (size_t i=0; i<ROWS; ++i) {
            if (strlen(rows[i].code)!=len || !match(pattern,rows[i].code)) continue;
            for (const char *p=rows[i].chars; *p;) {
                size_t k;
                uint32_t r=decode(p,&k);
                if ((r>=0x3400 && r<=0x4DBF)==rare && !(seen[r>>3]&1<<(r&7))) {
                    seen[r>>3]|=(uint8_t)(1<<(r&7));
                    if (out) memcpy(out+n,p,k);
                    n+=k;
                }
                p+=k;
            }
        }
    return n;
}

char *zc_cangjie_match(const char *pattern) {
    if (!zc_cangjie_pattern(pattern) || strspn(pattern,"*")==strlen(pattern)) return NULL;
    // 先量長度再填：同 Go 的 Match，擴充 A（少用）排在其他字之後。
    // shortcut: 每次掃整張碼表數次；慢了再依萬用字元前的字首縮小範圍。
    uint8_t *seen=calloc(0x110000/8,1);
    if (!seen) return NULL;
    size_t n=collect(pattern,true,seen,NULL,collect(pattern,false,seen,NULL,0));
    char *out=n ? malloc(n+1) : NULL;
    if (out) {
        memset(seen,0,0x110000/8);
        out[collect(pattern,true,seen,out,collect(pattern,false,seen,out,0))]=0;
    }
    free(seen);
    return out;
}

bool zc_cangjie_viable(const char *pattern) {
    if (!pattern || !strchr(pattern,'*')) return zc_cangjie_prefix(pattern);
    if (!zc_cangjie_pattern(pattern)) return false;
    char tail[ZC_CANGJIE_MAX+2];
    snprintf(tail,sizeof tail,"%s*",pattern);
    for (size_t i=0; i<ROWS; ++i) if (match(tail,rows[i].code)) return true;
    return false;
}

const char *zc_cangjie_code_of(const char *ch) {
    size_t k=strlen(ch);
    for (size_t len=1; len<=ZC_CANGJIE_MAX; ++len)
        for (size_t i=0; i<ROWS; ++i) {
            if (strlen(rows[i].code)!=len) continue;
            for (const char *p=rows[i].chars; (p=strstr(p,ch)); ++p)
                if (((unsigned char)p[k]&0xC0)!=0x80) return rows[i].code; // 整個字相符，不是另一個字的一部分
        }
    return NULL;
}

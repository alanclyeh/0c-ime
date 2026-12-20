#include "cangjie.h"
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

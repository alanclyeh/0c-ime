#include "follow.h"
#include "custom.h"
#include "store.h"
#include "scalar.h"
#include "search.h"

#include <math.h>
#include <stdlib.h>
#include <string.h>

// 切在某個位置的一種切法：最後一個詞，以及切成這樣的機率。
typedef struct {
    zc_entry word;
    uint32_t id;
    double mass;
} ending;

typedef struct {
    ending items[ZC_FOLLOW_TEXT];
    size_t count;
} endings;

// 一個詞還沒打的部分與它的機率。text 借用詞表。
typedef struct {
    const char *text;
    size_t bytes;
    double mass;
} rest;

typedef struct {
    const zc_lm *lm;
    const zc_personal *model;
    rest *rests;
    size_t cap, count;
    const ending *left;
    bool failed;
} follow;

static size_t characters(zc_entry w) {
    size_t n=0;
    for (size_t i=0; i<w.bytes; ++i) n+=(w.surface[i]&0xc0)!=0x80;
    return n;
}

// 同 Go 的 personal.Model.Prob：自訂詞彙裡的詞，詞頻至少是同字數的下限。
static double probability(const follow *f, const ending *left, zc_entry w, uint32_t id, double bi) {
    double uni=zc_lm_uni(f->lm,id);
    if (zc_custom_has(f->model->custom,w)) uni=fmax(uni,zc_lm_custom_floor(f->lm,characters(w)));
    return zc_probability(f->model,left->word,w,uni,bi,false,NULL);
}

static double reach(const follow *f, const endings *lefts, zc_entry w, uint32_t id) {
    double mass=0;
    for (size_t i=0; i<lefts->count; ++i) {
        const ending *left=&lefts->items[i];
        mass+=left->mass*probability(f,left,w,id,zc_lm_bi(f->lm,left->id,id));
    }
    return mass;
}

static bool add(follow *f, const char *word, size_t bytes, double mass) {
    rest *rests=zc_grow(f->rests,&f->cap,f->count+1,sizeof(*rests));
    if (!rests) return false;
    f->rests=rests;
    rests[f->count++]=(rest){word,bytes,mass};
    return true;
}

static void successor(void *host, const char *word, size_t bytes, double bi) {
    follow *f=host;
    zc_entry w={.surface=word,.bytes=bytes};
    if (f->failed) return;
    double p=probability(f,f->left,w,zc_lm_find(f->lm,word,bytes),bi);
    f->failed=!add(f,word,bytes,f->left->mass*p);
}

// 第 at 位元組起的那個字的長度。結束或不是漢字時是 0。
static size_t han(const rest *r, size_t at) {
    const char *p=r->text+at, *end=r->text+r->bytes;
    uint32_t c;
    if (p>=end || !zc_next_scalar(&p,end,&c) || !zc_is_han(c)) return 0;
    return (size_t)(p-r->text)-at;
}

// 從第一個字起，逐字選出機率合計超過 floor 的字。超過一半的字只可能有一個，
// 加權的多數決走一遍就找得到，再核對實際的合計。
static size_t majority(rest *rests, size_t count, double floor) {
    size_t at=0;
    for (int step=0; step<ZC_FOLLOW_TEXT; ++step) {
        const char *best=NULL;
        size_t size=0, kept=0;
        double lead=0, mass=0;
        for (size_t i=0; i<count; ++i) {
            const char *c=rests[i].text+at;
            size_t n=han(&rests[i],at);
            if (n==size && (!n || !memcmp(c,best,n))) lead+=rests[i].mass;
            else if (rests[i].mass>lead) {
                best=c;
                size=n;
                lead=rests[i].mass-lead;
            } else lead-=rests[i].mass;
        }
        for (size_t i=0; size && i<count; ++i) {
            if (han(&rests[i],at)!=size || memcmp(rests[i].text+at,best,size)) continue;
            mass+=rests[i].mass;
            rests[kept++]=rests[i];
        }
        if (mass<=floor) break;
        count=kept;
        at+=size;
    }
    return at;
}

bool zc_follow_complete(const zc_personal *p, const char *text, char out[ZC_COMPLETE_BYTES]) {
    // at 是尾端漢字段最後 ZC_CUSTOM_LENGTH 個字的起點；更長的後綴不可能是詞的開頭。
    const char *at[ZC_CUSTOM_LENGTH], *end=text+strlen(text), *next=text;
    size_t n=0;
    *out=0;
    while (next<end) {
        const char *c=next;
        uint32_t r;
        if (!zc_next_scalar(&next,end,&r)) return false;
        if (!zc_is_han(r)) { n=0; continue; }
        if (n==ZC_CUSTOM_LENGTH) memmove(at,at+1,--n*sizeof(*at));
        at[n++]=c;
    }
    bool matched=false, split=false;
    int64_t best=0;
    zc_entry w;
    for (size_t i=0; zc_custom_entry(p->custom,i,&w,NULL); ++i) {
        for (size_t k=0; k+1<n; ++k) {
            size_t typed=(size_t)(end-at[k]);
            if (w.bytes<=typed || memcmp(w.surface,at[k],typed)) continue;
            const blob *v=wordval(p,WORD_EV,w);
            int64_t used=v ? usage(v).updated : -1;
            const char *rest=w.surface+typed;
            size_t bytes=w.bytes-typed;
            if (!matched || used>best) {
                memcpy(out,rest,bytes);
                out[bytes]=0;
                best=used;
                split=false;
            } else if (used==best && (strlen(out)!=bytes || memcmp(out,rest,bytes))) split=true;
            matched=true;
            break;
        }
    }
    if (split) *out=0;
    return matched;
}

bool zc_follow(const zc_lm *lm, const zc_personal *p, const char *text, bool start, char out[ZC_FOLLOW_BYTES]) {
    // 只留最後一段連續的漢字，最多 ZC_FOLLOW_TEXT 個。at 是每個字的起點。
    const char *at[ZC_FOLLOW_TEXT+1]={text}, *end=text+strlen(text), *next=text;
    size_t n=0;
    *out=0;
    while (next<end) {
        const char *c=next;
        uint32_t r;
        if (!zc_next_scalar(&next,end,&r)) return true;
        if (!zc_is_han(r)) { n=0; start=true; continue; }
        if (n==ZC_FOLLOW_TEXT) {
            memmove(at,at+1,(n-1)*sizeof(*at));
            --n;
            start=false;
        }
        at[n++]=c;
    }
    if (!n) return true;
    at[n]=end;

    follow f={.lm=lm,.model=p};
    endings ends[ZC_FOLLOW_TEXT+1]={0};
    zc_entry first=start ? zc_bos() : (zc_entry){.surface=""};
    ends[0].items[ends[0].count++]=(ending){first,zc_lm_find(lm,first.surface,first.bytes),1};
    for (size_t i=1; i<=n; ++i) for (size_t k=0; k<i; ++k) {
        zc_entry w={.surface=at[k],.bytes=(size_t)(at[i]-at[k])};
        uint32_t id=zc_lm_find(lm,w.surface,w.bytes);
        if (i-k>1 && id==ZC_UNSEEN_ID) continue;
        double mass=reach(&f,&ends[k],w,id);
        if (mass>0) ends[i].items[ends[i].count++]=(ending){w,id,mass};
    }

    double total=0;
    for (size_t i=0; i<n && !f.failed; ++i) {
        size_t typed=(size_t)(end-at[i]);
        uint32_t id, last;
        zc_lm_prefixed(lm,at[i],typed,&id,&last);
        for (; id<last && !f.failed; ++id) {
            zc_entry w={0};
            w.surface=zc_lm_word(lm,id,&w.bytes);
            double mass=reach(&f,&ends[i],w,id);
            total+=mass;
            f.failed=!add(&f,w.surface+typed,w.bytes-typed,mass);
        }
    }
    for (size_t i=0; i<ends[n].count && !f.failed; ++i) {
        f.left=&ends[n].items[i];
        total+=f.left->mass;
        zc_lm_successors(lm,f.left->id,successor,&f);
    }
    if (!f.failed && f.count) {
        size_t bytes=majority(f.rests,f.count,total/2);
        // 選出的字都留在第一筆，majority 至少留一筆。
        memcpy(out,f.rests[0].text,bytes);
        out[bytes]=0;
    }
    free(f.rests);
    return !f.failed;
}

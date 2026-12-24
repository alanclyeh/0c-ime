#include "cangjie_misses.h"
#include "store.h"

// 上限與連續打對幾次就移除，同 Go 的 cangjieMissLimit、cangjieMissLearned。
enum { LIMIT=200, LEARNED=3 };

static const zc_cangjie_miss *record(const node *x) { return (const zc_cangjie_miss *)x->v->data; }

static void drop_oldest(zc_personal *p) {
    const node *oldest=NULL;
    for (const node *x=p->fields[CANGJIE_MISSES].head; x; x=x->next) {
        if (!x->v) continue;
        int64_t at=record(x)->updated;
        if (!oldest || at<record(oldest)->updated || (at==record(oldest)->updated && strcmp(x->key,oldest->key)<0)) oldest=x;
    }
    if (oldest) drop(p,CANGJIE_MISSES,oldest->key);
}

bool zc_cangjie_missed(zc_personal *p, const char *word, const char *code, const char *typed) {
    zc_cangjie_miss m={0};
    if (strlen(code)>=sizeof(m.code) || strlen(typed)>=sizeof(m.typed)) return false;
    const blob *old=get(p,CANGJIE_MISSES,word);
    if (old) m.count=((const zc_cangjie_miss *)old->data)->count;
    if (m.count<UINT32_MAX) ++m.count;
    m.updated=p->wall_time;
    strcpy(m.code,code);
    strcpy(m.typed,typed);
    p->writing=true;
    if (!old && p->fields[CANGJIE_MISSES].used>=LIMIT) drop_oldest(p);
    putval(p,CANGJIE_MISSES,word,&m,sizeof m);
    return finish(p,p->serial,NULL);
}

bool zc_cangjie_typed(zc_personal *p, const char *word) {
    const blob *old=get(p,CANGJIE_MISSES,word);
    if (!old) return true;
    zc_cangjie_miss m=*(const zc_cangjie_miss *)old->data;
    p->writing=true;
    if (++m.right>=LEARNED) drop(p,CANGJIE_MISSES,word);
    else putval(p,CANGJIE_MISSES,word,&m,sizeof m);
    return finish(p,p->serial,NULL);
}

static int by_count(const void *a, const void *b) {
    const zc_cangjie_missed_word *x=a, *y=b;
    if (x->miss.count!=y->miss.count) return x->miss.count<y->miss.count ? 1 : -1;
    if (x->miss.updated!=y->miss.updated) return x->miss.updated<y->miss.updated ? 1 : -1;
    return strcmp(x->word,y->word);
}

bool zc_cangjie_missed_list(const zc_personal *p, zc_cangjie_missed_word **out, size_t *count) {
    *out=NULL;
    *count=0;
    size_t used=p->fields[CANGJIE_MISSES].used;
    if (!used) return true;
    zc_cangjie_missed_word *rows=malloc(used*sizeof(*rows));
    if (!rows) return false;
    size_t n=0;
    for (const node *x=p->fields[CANGJIE_MISSES].head; x; x=x->next)
        rows[n++]=(zc_cangjie_missed_word){x->key,*record(x)};
    qsort(rows,n,sizeof(*rows),by_count);
    *out=rows;
    *count=n;
    return true;
}

bool zc_cangjie_forget(zc_personal *p, const char *const *words, size_t count, bool *changed) {
    *changed=false;
    p->writing=true;
    for (size_t i=0; i<count; ++i) {
        if (!get(p,CANGJIE_MISSES,words[i])) continue;
        *changed=true;
        drop(p,CANGJIE_MISSES,words[i]);
    }
    return finish(p,p->serial,NULL);
}

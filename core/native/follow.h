#ifndef ZC_FOLLOW_H
#define ZC_FOLLOW_H

#include "adapt.h"
#include "custom.h"

// 用到的前文字數，也是詞與提示的最長字數，同 Go 的 core/follow.MaxText。
enum { ZC_FOLLOW_TEXT=8, ZC_FOLLOW_BYTES=4*ZC_FOLLOW_TEXT+1 };
// 我的詞彙補完的提示可以比 ZC_FOLLOW_TEXT 長。
enum { ZC_COMPLETE_BYTES=4*ZC_CUSTOM_LENGTH+1 };

// 猜 text 之後最有把握的字詞，規則同 Go 的 core/follow。沒有把握時 out 是空字串，記憶體不足時回傳 false。
// start 表示 text 前面是句首或標點。
bool zc_follow(const zc_lm *lm, const zc_personal *p, const char *text, bool start, char out[ZC_FOLLOW_BYTES]);

// 我的詞彙補完，規則同 Go 的 follow.Complete。回傳是否有詞符合，out 是剩下的部分或空字串。
bool zc_follow_complete(const zc_personal *p, const char *text, char out[ZC_COMPLETE_BYTES]);

#endif

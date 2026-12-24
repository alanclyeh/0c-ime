// 介面的名稱與對外連結依平台而定：macOS 版是獨立的修改版 0cj（platforms/macos/independent-app.md），
// 不能自稱靈犀注音，也不能把使用者帶到官網或官方信箱；Linux 與 Windows 原樣不動。
// 只處理畫面自己寫的字串；使用者的資料（風格名稱、詞、片語）不可以經過 text()。
(function () {
  'use strict';

  const REPO = 'https://github.com/alanclyeh/0cj-ime';
  const OFFICIAL = {
    mac: false,
    text: (s) => s,
    guideUrl: 'https://0c.biggo.com/guide/settings/',
    updatesUrl: 'https://0c.biggo.com/updates/',
  };
  const MAC = {
    mac: true,
    // 換上 0cj，和相鄰的中文字之間空一格。
    text: (s) => s.replace(/靈犀注音|靈犀/g, '0cj')
      .replace(/([\u4e00-\u9fff])(?=0cj)/g, '$1 ')
      .replace(/0cj(?=[\u4e00-\u9fff])/g, '0cj '),
    guideUrl: REPO,
    updatesUrl: REPO + '/releases',
    issuesUrl: REPO + '/issues',
  };

  window.ZcBrand = (platform) => (/^macos\//.test(platform || '') ? MAC : OFFICIAL);
})();

// macOS 版（0cj）的名稱與對外連結（ui/brand.js）：node --test platforms/settings/test/
// 由 scripts/test_release.py 在有 node 時執行。
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

globalThis.window = globalThis;
require('../ui/brand.js');
require('../ui/item-help.js');
require('../ui/vocab-text.js');
const brand = window.ZcBrand;
const H = window.ZcItemHelp;
const ui = (name) => fs.readFileSync(path.join(__dirname, '../ui', name), 'utf8');
const OTHERS = ['linux/x86_64', 'windows/x86_64', '', undefined];

test('Linux、Windows（以及還不知道平台時）一字不改，連官網', () => {
  for (const platform of OTHERS) {
    const b = brand(platform);
    assert.strictEqual(b.mac, false);
    assert.strictEqual(b.text('請重新安裝靈犀注音。靈犀學到的'), '請重新安裝靈犀注音。靈犀學到的');
    assert.strictEqual(b.guideUrl, 'https://0c.biggo.com/guide/settings/');
    assert.strictEqual(b.updatesUrl, 'https://0c.biggo.com/updates/');
  }
});

test('macOS：名稱換成 0cj，和中文之間空一格', () => {
  const { text } = brand('macos/aarch64');
  assert.strictEqual(text('靈犀注音'), '0cj');
  assert.strictEqual(text('靈犀注音設定'), '0cj 設定');
  assert.strictEqual(text('請重新安裝靈犀注音。'), '請重新安裝 0cj。');
  assert.strictEqual(text('靈犀學到的'), '0cj 學到的');
  assert.strictEqual(text('‹ 靈犀學到的'), '‹ 0cj 學到的');
  assert.strictEqual(text('也看得到靈犀自己學到了什麼。'), '也看得到 0cj 自己學到了什麼。');
  assert.strictEqual(text('「靈犀注音設定」→「我的詞彙」'), '「0cj 設定」→「我的詞彙」');
});

test('macOS：說明、回報、更新紀錄都在自己的 repo', () => {
  const b = brand('macos/x86_64');
  assert.strictEqual(b.guideUrl, 'https://github.com/alanclyeh/0cj-ime');
  assert.strictEqual(b.issuesUrl, 'https://github.com/alanclyeh/0cj-ime/issues');
  assert.strictEqual(b.updatesUrl, 'https://github.com/alanclyeh/0cj-ime/releases');
});

test('macOS：逐項與頁首的「說明」連結不顯示；其他平台照舊', () => {
  const item = { key: 'keyboard-layout', help_url: 'https://0c.biggo.com/guide/settings/#keyboard-layout' };
  assert.strictEqual(H.url(item, 'macos/aarch64'), null);
  for (const page of ['styles', 'update', 'vocab']) assert.strictEqual(H.pageUrl(page, 'macos/aarch64'), null);
  for (const platform of ['linux/x86_64', 'windows/x86_64']) {
    assert.strictEqual(H.url(item, platform), item.help_url);
    assert.strictEqual(H.pageUrl('vocab', platform), 'https://0c.biggo.com/guide/settings/#vocab');
  }
});

test('匯出檔的檔頭：macOS 寫 0cj，匯入照樣讀得回來', () => {
  const T = window.ZcVocabText;
  const words = [{ word: '靈犀', readings: ['ㄌㄧㄥˊ ㄒㄧ'] }]; // 使用者的詞不受影響
  const date = new Date(2026, 10, 4);
  const mac = T.format({ words, date, platform: 'macos/aarch64' });
  const header = mac.split('\n').filter((line) => line.startsWith('#')).join('\n');
  assert.match(header, /^# 0cj「我的詞彙」（2026-11-04 匯出/);
  assert.match(header, /開「0cj 設定」/);
  assert.doesNotMatch(header, /靈犀/);
  assert.deepStrictEqual(T.parse(mac).words.map((w) => w.word), ['靈犀']);
  assert.match(T.format({ words, date, platform: 'linux/x86_64' }), /^# 靈犀注音「我的詞彙」/);
});

test('畫面在其他腳本之前載入 brand.js', () => {
  const html = ui('index.html');
  assert.ok(html.indexOf('brand.js') > 0 && html.indexOf('brand.js') < html.indexOf('engine-state.js'));
});

// app.js 沒有可以在 node 裡跑的畫面：寫死的字串裡出現官方名稱的每一行，都要經過 brand，或是只在其他平台顯示。
test('畫面的字串沒有漏掉的官方名稱與連結', () => {
  const allowed = {
    'app.js': /brand\(\)\.text|read_only:|修改自靈犀注音|PAGE_ENTRIES|description:|: '靈犀注音可能|SUPPORT_EMAIL =|這份靈犀注音是用系統的套件管理員/,
    'vocab.js': /bt\(/,
    'vocab-text.js': /bt\(/,
    'models.js': /ZcBrand/,
    'personal-reset.js': /desc:/,
    'item-help.js': /GUIDE|PAGE_ANCHORS/,
    'brand.js': /./,
  };
  for (const name of fs.readdirSync(path.join(__dirname, '../ui')).filter((n) => n.endsWith('.js'))) {
    const left = ui(name).split('\n').filter((line) => !/^\s*\/\//.test(line))
      .map((line) => line.replace(/\s\/\/ .*$/, ''))
      .filter((line) => /靈犀|biggo/.test(line) && !(allowed[name] && allowed[name].test(line)));
    assert.deepStrictEqual(left, [], name);
  }
});

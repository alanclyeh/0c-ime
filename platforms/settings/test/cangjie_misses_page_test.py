"""Real-browser tests for the 「常打錯的字」 tab: python3 platforms/settings/test/cangjie_misses_page_test.py

Same setup as item_help_page_test.py: the real HTML/CSS/JS with real `0c-update settings -json`,
only the Tauri command boundary is mocked.
"""
import json
import os
from pathlib import Path
import sys
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parent))
import item_help_page_test as base  # noqa: E402

MISSES = [
    {"word": "我", "code": "hqi", "radicals": "竹手戈", "typed": "h*i", "count": 3},
    {"word": "龜", "code": "nxu", "radicals": "弓重山", "typed": "n*", "count": 1},
]
TAB = "#vtab-misses"


class CangjieMissesTests:
    setUpClass = classmethod(base.ItemHelpTests.setUpClass.__func__)
    tearDownClass = classmethod(base.ItemHelpTests.tearDownClass.__func__)

    def open(self, layout, misses=MISSES, width=960):
        settings = json.loads(json.dumps(self.settings))
        next(item for item in settings["items"] if item["key"] == "keyboard-layout")["value"] = layout
        self.page = self.browser.new_page(viewport={"width": width, "height": 680})
        self.addCleanup(self.page.close)
        self.errors = []
        self.page.on("pageerror", lambda error: self.errors.append(str(error)))
        self.page.add_init_script("""
          window.setInterval = (fn, ms) => { if (ms === 15000) window.testRefresh = fn; };
          window.testSettings = SETTINGS; window.testMisses = MISSES; window.testRequests = [];
          window.__TAURI__ = {
            core: {invoke: async (command, args) => {
              if (command === 'app_info') return {platform: 'macos/arm64'};
              if (command === 'get_settings') return structuredClone(window.testSettings);
              if (command === 'get_status') return {schema: 1, installed: '0.9.6', mode: 'manual', runtime: {state: 'running'}, update: {state: 'never_checked'}};
              if (command === 'vocab_request') {
                const {op, texts} = args.request;
                window.testRequests.push(args.request);
                const reply = {ok: true, version: 1, count: 0, limit: 10000};
                if (op.startsWith('cangjie-')) {
                  if (!window.testMisses) return {ok: false, error: {code: 'engine', message: '引擎沒有在執行'}};
                  if (op === 'cangjie-forget') window.testMisses = window.testMisses.filter((m) => !texts.includes(m.word));
                  if (window.testMisses.length) reply.cangjie_misses = window.testMisses;
                }
                return reply;
              }
              return null;
            }}, event: {listen: async () => () => {}}
          };
        """.replace("SETTINGS", json.dumps(settings, ensure_ascii=False)).replace("MISSES", json.dumps(misses, ensure_ascii=False)))
        self.page.goto(f"http://127.0.0.1:{self.server.server_port}/index.html?page=vocab")
        self.page.locator(TAB).wait_for(state="attached")

    def rows(self):
        return [" ".join(text.split()) for text in self.page.locator(".vrow.miss").all_inner_texts()]

    def test_lists_and_removes(self):
        self.open("cangjie")
        self.page.locator(TAB).click()
        self.page.locator(".vrow.miss").first.wait_for()
        self.assertEqual(self.rows(), ["我 竹手戈 hqi 上次打 h*i 3 次 移除", "龜 弓重山 nxu 上次打 n* 1 次 移除"])
        if os.environ.get("SHOT"):
            self.page.screenshot(path=os.environ["SHOT"])
        self.page.get_by_role("button", name="移除「我」").click()
        self.page.wait_for_function("document.querySelectorAll('.vrow.miss').length === 1")
        self.assertEqual(self.page.evaluate("window.testRequests.at(-1)"), {"op": "cangjie-forget", "texts": ["我"]})
        self.page.get_by_role("button", name="移除「龜」").click()
        self.page.get_by_text("還沒有常打錯的字。").wait_for()
        self.assertEqual(self.errors, [])

    def test_only_with_cangjie(self):
        self.open("standard")
        self.page.locator("#vtab-words").wait_for()
        self.assertFalse(self.page.locator(TAB).is_visible())
        # 鍵盤操作也略過看不到的分頁。
        self.page.locator("#vtab-phrases").click()
        self.page.keyboard.press("ArrowRight")
        self.assertEqual(self.page.locator('.tab[aria-selected="true"]').inner_text(), "我加的詞")

    def test_follows_layout_change(self):
        self.open("cangjie")
        self.page.locator("#vtab-phrases").click()
        self.page.keyboard.press("ArrowRight")
        self.page.locator(".vrow.miss").first.wait_for()
        self.page.evaluate("""async () => {
          window.testSettings.items.find((item) => item.key === 'keyboard-layout').value = 'standard';
          await window.testRefresh();
        }""")
        self.page.locator(TAB).wait_for(state="hidden")
        self.assertTrue(self.page.locator("#vpanel-words").is_visible())
        self.assertFalse(self.page.locator("#vpanel-misses").is_visible())
        self.assertEqual(self.errors, [])

    def test_engine_down(self):
        self.open("cangjie", misses=None)
        self.page.locator(TAB).click()
        self.page.get_by_text("輸入法引擎執行時才看得到常打錯的字。").wait_for()

    def test_narrow_window_does_not_overflow(self):
        self.open("cangjie", width=600)
        self.page.locator(TAB).click()
        self.page.locator(".vrow.miss").first.wait_for()
        self.assertTrue(self.page.evaluate("[...document.querySelectorAll('.vrow.miss')].every((row) => row.scrollWidth <= row.clientWidth)"))


class ChromiumCangjieMissesTests(CangjieMissesTests, unittest.TestCase):
    launch = staticmethod(base.launch_chromium)


class WebKitCangjieMissesTests(CangjieMissesTests, unittest.TestCase):
    launch = staticmethod(base.launch_webkit)


if __name__ == "__main__":
    unittest.main()

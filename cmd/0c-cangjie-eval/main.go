// 0c-cangjie-eval 以真的 0c-server 與選字模型逐鍵打一般文字，量倉頡三代還要另外選字的次數。
// 量法與結果見 core/cangjie/evaluation.md。
package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/0c-biggo/0c-ime/bridge/ipc"
	"github.com/0c-biggo/0c-ime/core/cangjie"
	"github.com/0c-biggo/0c-ime/core/proto"
	"github.com/0c-biggo/0c-ime/internal/settings"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	server := flag.String("server", "build/native/0c-server", "C 引擎")
	data := flag.String("data", "assets/data", "字典")
	neural := flag.String("neural", "", "scripts/prepare_neural.py 組出的 neural 目錄")
	workers := flag.Int("workers", 1, "同時跑幾個引擎；太多會讓評分逾時")
	wildcards := flag.Int("wildcards", 2000, "量幾個字的「首碼*尾碼」")
	show := flag.Int("show", 15, "每一類列出幾種改變")
	context := flag.Bool("context", true, "「依前文選字」設定；關掉時萬用字元只照字頻排")
	flag.Parse()
	if *neural == "" || flag.NArg() == 0 || *workers < 1 {
		return errors.New("用法：0c-cangjie-eval -neural <目錄> <每行一句的文字檔>...")
	}
	lines, err := readLines(flag.Args())
	if err != nil {
		return err
	}
	jobs, total := plan(lines, newCodebook(), *wildcards)
	queue := make(chan []step, len(jobs))
	for _, job := range jobs {
		queue <- job
	}
	close(queue)
	results, failures := make([]report, *workers), make([]error, *workers)
	var wg sync.WaitGroup
	for i := range *workers {
		wg.Go(func() { results[i], failures[i] = typeAll(*server, *data, *neural, *context, queue) })
	}
	wg.Wait()
	if err := errors.Join(failures...); err != nil {
		return err
	}
	r := newReport()
	for _, part := range results {
		r.add(part)
	}
	total.print(len(lines))
	r.print(*show)
	return nil
}

// readLines 讀文字檔，去掉頭尾空白、空行與重複的行。
func readLines(paths []string) ([]string, error) {
	var lines []string
	seen := map[string]bool{}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		for line := range strings.Lines(string(raw)) {
			if line = strings.TrimSpace(line); line != "" && !seen[line] {
				seen[line] = true
				lines = append(lines, line)
			}
		}
	}
	return lines, nil
}

// codebook 是每個字在兩種打法下的碼。
type codebook struct {
	best  map[string]string // 排得最前面的碼，會用難字鍵 x 避開同碼的字：午 xoj
	plain map[string]string // 有不含 x、z 的碼就用它：午 oj
}

func newCodebook() codebook {
	type choice struct {
		code string
		rank int
	}
	all := map[string][]choice{}
	for _, code := range cangjie.Codes() {
		for rank, char := range cangjie.Lookup(code) {
			all[char] = append(all[char], choice{code, rank})
		}
	}
	book := codebook{map[string]string{}, map[string]string{}}
	byRank := func(a, b choice) int {
		return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(len(a.code), len(b.code)))
	}
	special := func(c choice) int {
		if strings.ContainsAny(c.code, "xz") {
			return 1
		}
		return 0
	}
	for char, choices := range all {
		book.best[char] = slices.MinFunc(choices, byRank).code
		book.plain[char] = slices.MinFunc(choices, func(a, b choice) int {
			return cmp.Or(cmp.Compare(special(a), special(b)), byRank(a, b))
		}).code
	}
	return book
}

// step 打一個字。text 沒有碼時只清掉前文。
type step struct {
	text, best, plain string
	wildcard          string // 空字串表示不量
	han               bool
}

type totals struct{ han, uncoded, typed int }

func (t totals) print(lines int) {
	fmt.Printf("文字：%d 行，%d 個漢字，%d 個沒有碼\n", lines, t.han, t.uncoded)
	fmt.Printf("實際打字：%d 個漢字；其餘的碼都只有一個字，不必打也知道不用選字\n", t.typed)
}

// plan 把每行變成按鍵。最後一個要量的字之後不影響結果，不打。wildcards 個萬用字元平均分散在所有合格的字裡。
func plan(lines []string, book codebook, wildcards int) ([][]step, totals) {
	var total totals
	long := func(code string) bool { return len(code) >= 3 }
	eligible := 0
	for _, line := range lines {
		for _, r := range line {
			if unicode.Is(unicode.Han, r) && long(book.best[string(r)]) {
				eligible++
			}
		}
	}
	var jobs [][]step
	seen := 0
	for _, line := range lines {
		var job []step
		end := 0
		for _, r := range line {
			char := string(r)
			s := step{text: char, best: book.best[char], plain: book.plain[char], han: unicode.Is(unicode.Han, r)}
			if s.han {
				total.han++
				if s.best == "" {
					total.uncoded++
				}
				if long(s.best) {
					if seen*wildcards/max(eligible, 1) != (seen+1)*wildcards/max(eligible, 1) {
						s.wildcard = s.best[:1] + cangjie.Wildcard + s.best[len(s.best)-1:]
					}
					seen++
				}
			}
			job = append(job, s)
			if s.han && (s.wildcard != "" || len(cangjie.Lookup(s.best)) > 1 || len(cangjie.Lookup(s.plain)) > 1) {
				end = len(job)
			}
		}
		if end > 0 {
			jobs = append(jobs, job[:end])
			for _, s := range job[:end] {
				if s.han && s.best != "" {
					total.typed++
				}
			}
		}
	}
	return jobs, total
}

// tally 比較第一個字與反白的字。
type tally struct {
	n, before, after int            // before、after 是要另外選字的次數
	changed          map[string]int // 「原本→現在（應為）」
	wrong            map[string]int // 現在仍選錯的字
}

func (t *tally) count(want, before, after string) {
	t.n++
	if before != want {
		t.before++
	}
	if after != want {
		t.after++
		t.wrong[want+"（反白"+after+"）"]++
		if before == want {
			t.changed[want+"→"+after]++
		}
	}
}

// summary 回傳改對與改錯的次數。原本選錯、換了反白仍選錯的兩邊都不算。
func (t *tally) summary() (fixed, broken int) {
	broken = sum(t.changed)
	return t.before - t.after + broken, broken
}

type report struct {
	best, plain, wildcard *tally
	latency               []int64 // 每鍵的引擎時間（微秒）
	slow                  int     // 接近評分時限的按鍵，可能沒有評到分
}

// slowUS 比評分時限 100 毫秒略短。
const slowUS = 95_000

func newReport() report {
	t := func() *tally { return &tally{changed: map[string]int{}, wrong: map[string]int{}} }
	return report{best: t(), plain: t(), wildcard: t()}
}

func (r *report) add(o report) {
	for _, p := range [][2]*tally{{r.best, o.best}, {r.plain, o.plain}, {r.wildcard, o.wildcard}} {
		p[0].n += p[1].n
		p[0].before += p[1].before
		p[0].after += p[1].after
		for k, v := range p[1].changed {
			p[0].changed[k] += v
		}
		for k, v := range p[1].wrong {
			p[0].wrong[k] += v
		}
	}
	r.latency = append(r.latency, o.latency...)
	r.slow += o.slow
}

func (r *report) print(show int) {
	for _, row := range []struct {
		name string
		*tally
	}{{"避開同碼的碼", r.best}, {"不用難字鍵的碼", r.plain}, {"首碼*尾碼", r.wildcard}} {
		fixed, broken := row.summary()
		fmt.Printf("\n%s：同碼有兩個字以上的 %d 字，要選字 %d → %d，改對 %d，改錯 %d\n", row.name, row.n, row.before, row.after, fixed, broken)
		fmt.Println("  改錯：", top(row.changed, show))
		fmt.Println("  仍要選字：", top(row.wrong, show))
	}
	slices.Sort(r.latency)
	if n := len(r.latency); n > 0 {
		fmt.Printf("\n每鍵引擎時間：%d 鍵，p50 %.1f、p95 %.1f、最慢 %.1f 毫秒；%d 鍵接近或超過評分時限\n",
			n, float64(r.latency[n/2])/1000, float64(r.latency[n*95/100])/1000, float64(r.latency[n-1])/1000, r.slow)
	}
}

func sum(m map[string]int) (n int) {
	for _, v := range m {
		n += v
	}
	return n
}

func top(m map[string]int, n int) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int { return cmp.Or(cmp.Compare(m[b], m[a]), cmp.Compare(a, b)) })
	var out []string
	for _, k := range keys[:min(n, len(keys))] {
		out = append(out, fmt.Sprintf("%s %d", k, m[k]))
	}
	return strings.Join(out, "、")
}

func typeAll(server, data, neural string, context bool, queue <-chan []step) (report, error) {
	r := newReport()
	e, err := start(server, data, neural, context)
	if err != nil {
		return r, err
	}
	defer e.close()
	for job := range queue {
		if err := e.typeLine(job, &r); err != nil {
			return r, err
		}
	}
	return r, e.ready()
}

// engine 是一個 0c-server 與它的連線。
type engine struct {
	dir     string
	cmd     *exec.Cmd
	conn    net.Conn
	session uint64
	report  *report
}

func start(server, data, neural string, context bool) (_ *engine, err error) {
	dir, err := os.MkdirTemp("", "zc") // socket 路徑有長度上限
	if err != nil {
		return nil, err
	}
	e := &engine{dir: dir}
	defer func() {
		if err != nil {
			e.close()
		}
	}()
	for name, target := range map[string]string{"data": data, "neural": neural} { // 模型從字典旁邊的 neural 目錄找
		if target, err = filepath.Abs(target); err != nil {
			return nil, err
		}
		if err = os.Symlink(target, filepath.Join(dir, name)); err != nil {
			return nil, err
		}
	}
	config := fmt.Sprintf(`{"schema":1,"keyboard_layout":"cangjie","selection":"neural","document_context":%v}`, context)
	if err = os.WriteFile(filepath.Join(dir, settings.FileName), []byte(config), 0o600); err != nil {
		return nil, err
	}
	sock := filepath.Join(dir, "c.sock")
	e.cmd = exec.Command(server, "-data", filepath.Join(dir, "data"), "-user", filepath.Join(dir, "user.json"), "-socket", sock, "-legacy-socket", "")
	e.cmd.Stderr = os.Stderr
	if err = e.cmd.Start(); err != nil {
		return nil, err
	}
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if e.conn == nil {
			e.conn, _ = net.Dial("unix", sock)
		}
		if e.conn != nil && e.ready() == nil {
			return e, nil
		}
		if time.Now().After(deadline) {
			return nil, errors.New("引擎或選字模型沒有就緒")
		}
	}
}

func (e *engine) close() {
	if e.conn != nil {
		e.conn.Close()
	}
	if e.cmd != nil && e.cmd.Process != nil {
		e.cmd.Process.Signal(os.Interrupt)
		e.cmd.Wait()
	}
	os.RemoveAll(e.dir)
}

func (e *engine) call(req ipc.Envelope) (ipc.Reply, error) {
	var reply ipc.Reply
	if err := ipc.WriteFrame(e.conn, req); err != nil {
		return reply, err
	}
	if err := ipc.ReadFrame(e.conn, &reply); err != nil {
		return reply, err
	}
	if !reply.OK {
		return reply, fmt.Errorf("%s：%s", req.Op, reply.Error)
	}
	return reply, nil
}

// ready 確認選字模型可用。沒有評分時引擎退回固定順序，看起來像選錯字。
func (e *engine) ready() error {
	reply, err := e.call(ipc.Envelope{Op: ipc.OpHealth})
	if err == nil && reply.Info["selection_state"] != "ready" {
		info, _ := json.Marshal(reply.Info)
		err = fmt.Errorf("選字模型不在就緒狀態：%s", info)
	}
	return err
}

func (e *engine) send(req proto.Request) (*proto.Snapshot, error) {
	reply, err := e.call(ipc.Envelope{Op: ipc.OpHandle, Session: e.session, Req: &req})
	if err != nil {
		return nil, err
	}
	if reply.Snapshot == nil {
		return nil, fmt.Errorf("%+v 沒有回傳畫面", req)
	}
	if req.Type == proto.Key {
		e.report.latency = append(e.report.latency, reply.EngineUS)
		if reply.EngineUS >= slowUS {
			e.report.slow++
		}
	}
	return reply.Snapshot, nil
}

// typeLine 在新的輸入框打一行。每個字先量再送出，送出的一定是正確的字，後面的字才有正確的前文。
func (e *engine) typeLine(job []step, r *report) error {
	e.report = r
	reply, err := e.call(ipc.Envelope{Op: ipc.OpOpen, Version: proto.Version})
	if err != nil {
		return err
	}
	e.session = reply.Session
	if _, err := e.send(proto.Request{Type: proto.Context, ContextEnabled: true}); err != nil {
		return err
	}
	for _, s := range job {
		if s.best == "" {
			if _, err := e.send(proto.Request{Type: proto.Context}); err != nil {
				return err
			}
			continue
		}
		if err := e.typeChar(s, r); err != nil {
			return fmt.Errorf("「%s」：%w", s.text, err)
		}
	}
	_, err = e.call(ipc.Envelope{Op: ipc.OpClose, Session: e.session})
	return err
}

func (e *engine) typeChar(s step, r *report) error {
	if s.wildcard != "" {
		list, err := e.probe(s.wildcard)
		if err != nil {
			return err
		}
		first, _ := cangjie.Match(s.wildcard) // 沒有依字頻與前文排列時的順序
		r.wildcard.count(s.text, first[0], list.Items[list.Highlight].Text)
	}
	if s.han && s.plain != s.best && len(cangjie.Lookup(s.plain)) > 1 {
		list, err := e.probe(s.plain)
		if err != nil {
			return err
		}
		r.plain.count(s.text, cangjie.Lookup(s.plain)[0], list.Items[list.Highlight].Text)
	}
	list, err := e.typeCode(s.best)
	if err != nil {
		return err
	}
	if s.han && len(cangjie.Lookup(s.best)) > 1 {
		first, now := cangjie.Lookup(s.best)[0], list.Items[list.Highlight].Text
		r.best.count(s.text, first, now)
		if s.plain == s.best {
			r.plain.count(s.text, first, now)
		}
	}
	at := slices.IndexFunc(list.Items, func(c proto.CandidateItem) bool { return c.Text == s.text })
	if at < 0 && !s.han { // 要翻頁才有的符號，當成沒有碼
		if _, err := e.send(proto.Request{Type: proto.Key, Key: proto.KeyEscape}); err != nil {
			return err
		}
		_, err := e.send(proto.Request{Type: proto.Context})
		return err
	}
	if at < 0 {
		return fmt.Errorf("%s 的第一頁沒有這個字", s.best)
	}
	snap, err := e.send(proto.Request{Type: proto.Select, Index: list.Items[at].ID})
	if err != nil {
		return err
	}
	if snap.Commit != s.text {
		return fmt.Errorf("%s 送出 %q", s.best, snap.Commit)
	}
	_, err = e.send(proto.Request{Type: proto.Context, On: true, ContextID: snap.ContextID})
	return err
}

func (e *engine) typeCode(code string) (*proto.CandidateList, error) {
	var snap *proto.Snapshot
	for i := range len(code) {
		var err error
		if snap, err = e.send(proto.Request{Type: proto.Key, Key: code[i : i+1]}); err != nil {
			return nil, err
		}
	}
	if snap.Candidates == nil || len(snap.Candidates.Items) == 0 {
		return nil, fmt.Errorf("%s 沒有候選", code)
	}
	return snap.Candidates, nil
}

// probe 打 code 看候選，再按 Esc 清掉，前文不變。
func (e *engine) probe(code string) (*proto.CandidateList, error) {
	list, err := e.typeCode(code)
	if err == nil {
		_, err = e.send(proto.Request{Type: proto.Key, Key: proto.KeyEscape})
	}
	return list, err
}

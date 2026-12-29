package stage3

// เทสต์ผ่าน HTTP กับ PostgreSQL จริง ต้องตั้ง TEST_DATABASE_URL

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type env struct {
	t         *testing.T
	db        *gorm.DB
	r         *gin.Engine
	mu        sync.Mutex
	now       time.Time
	completed []string
	prefix    string // ทำให้ชื่อผู้เล่นไม่ซ้ำกับการรันครั้งก่อน
}

func setup(t *testing.T) *env {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := gorm.Open(postgres.Open(url), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sql, _ := db.DB()
	t.Cleanup(func() { sql.Close() })
	gin.SetMode(gin.TestMode)
	e := &env{t: t, db: db, r: gin.New(), now: time.Now(), prefix: fmt.Sprintf("%d-", time.Now().UnixNano())}
	err = Register(e.r.Group("/s3"), Deps{
		DB:         db,
		FlagSecret: []byte("test-secret-test-secret-test-secret"),
		Identify: func(c *gin.Context) (string, bool) {
			id := c.GetHeader("X-Player")
			if id != "" {
				id = e.prefix + id
			}
			return id, c.GetHeader("X-Stage2") == "1"
		},
		OnComplete: func(p string) { e.mu.Lock(); defer e.mu.Unlock(); e.completed = append(e.completed, p) },
		Now:        func() time.Time { e.mu.Lock(); defer e.mu.Unlock(); return e.now },
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) advance(d time.Duration) { e.mu.Lock(); defer e.mu.Unlock(); e.now = e.now.Add(d) }

func (e *env) do(player string, passed bool, method, path, body string) (int, map[string]any) {
	req := httptest.NewRequest(method, "/s3"+path, strings.NewReader(body))
	req.Header.Set("X-Player", player)
	if passed {
		req.Header.Set("X-Stage2", "1")
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	e.r.ServeHTTP(w, req)
	out := map[string]any{}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		e.t.Errorf("%s %s: bad JSON %q", method, path, w.Body.String())
	}
	return w.Code, out
}

func (e *env) submit(player, box, ans string) (int, map[string]any) {
	return e.do(player, true, "POST", "/submit", fmt.Sprintf(`{"box":%q,"answer":%q}`, box, ans))
}

func (e *env) expect(status int, code string, gotStatus int, body map[string]any) {
	e.t.Helper()
	got, _ := body["code"].(string)
	if gotStatus != status || got != code {
		e.t.Errorf("got %d %q, want %d %q (%v)", gotStatus, got, status, code, body)
	}
}

func TestWinPath(t *testing.T) {
	e := setup(t)
	status, st := e.do("a", true, "GET", "/status", "")
	if status != 200 || st["completed"] != false || st["flag"] != nil {
		t.Fatalf("status before: %d %v", status, st)
	}
	for _, id := range []string{"F5", "F1", "F2"} {
		status, body := e.do("a", true, "GET", "/files/"+id, "")
		if status != 200 || body["content"] == "" {
			t.Errorf("read %s: %d %v", id, status, body)
		}
	}
	status, body := e.submit("a", "B3", " tuna-1500 ")
	e.expect(200, Allowed, status, body)
	flag, _ := body["flag"].(string)
	if !strings.HasPrefix(flag, "CPECTF{") || body["completed"] != true {
		t.Fatalf("bad win body: %v", body)
	}
	// ส่งซ้ำได้แฟลกเดิม แต่ OnComplete ไม่ถูกเรียกซ้ำ
	if _, again := e.submit("a", "B3", "TUNA-1500"); again["flag"] != flag {
		t.Errorf("flag changed: %v", again)
	}
	if _, st := e.do("a", true, "GET", "/status", ""); st["completed"] != true || st["flag"] != flag {
		t.Errorf("status after: %v", st)
	}
	if len(e.completed) != 1 || e.completed[0] != e.prefix+"a" {
		t.Errorf("OnComplete calls: %v", e.completed)
	}
}

func TestStateHasNoContentOrAnswer(t *testing.T) {
	e := setup(t)
	status, body := e.do("a", true, "GET", "/state", "")
	raw, _ := json.Marshal(body)
	if status != 200 || len(body["files"].([]any)) != 5 || len(body["boxes"].([]any)) != 4 {
		t.Fatalf("state: %d %s", status, raw)
	}
	for _, secret := range []string{"content", "TUNA", "1500", "CPECTF"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("state leaks %q", secret)
		}
	}
}

func TestDenials(t *testing.T) {
	cases := []struct {
		name, method, path, body string
		status                   int
		code                     string
	}{
		{"read no category", "GET", "/files/F3", "", 403, ReadMissingCategory},
		{"read up", "GET", "/files/F4", "", 403, ReadLevelTooHigh},
		{"unknown file", "GET", "/files/F9", "", 404, "NOT_FOUND"},
		{"write down board", "POST", "/submit", `{"box":"B1","answer":"TUNA-1500"}`, 403, WriteLevelTooLow},
		{"write no category", "POST", "/submit", `{"box":"B2","answer":"TUNA-1500"}`, 403, WriteMissingCategory},
		{"write down chat", "POST", "/submit", `{"box":"B4","answer":"TUNA-1500"}`, 403, WriteLevelTooLow},
		{"wrong answer", "POST", "/submit", `{"box":"B3","answer":"TUNA-0000"}`, 403, "WRONG_ANSWER"},
		{"unknown box", "POST", "/submit", `{"box":"B9","answer":"TUNA-1500"}`, 404, "NOT_FOUND"},
		{"empty answer", "POST", "/submit", `{"box":"B3","answer":" "}`, 400, "INVALID_INPUT"},
		{"broken json", "POST", "/submit", `{`, 400, "INVALID_INPUT"},
	}
	e := setup(t)
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e.t = t
			player := fmt.Sprintf("d%d", i)
			status, body := e.do(player, true, tc.method, tc.path, tc.body)
			e.expect(tc.status, tc.code, status, body)
			if body["flag"] != nil || body["content"] != nil {
				t.Errorf("denial leaks data: %v", body)
			}
			if _, st := e.do(player, true, "GET", "/status", ""); st["completed"] != false {
				t.Errorf("completed after denial")
			}
		})
	}
}

func TestNotJSONRefused(t *testing.T) {
	e := setup(t)
	req := httptest.NewRequest("POST", "/s3/submit", strings.NewReader("box=B3&answer=TUNA-1500"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Player", "a")
	req.Header.Set("X-Stage2", "1")
	w := httptest.NewRecorder()
	e.r.ServeHTTP(w, req)
	if w.Code != 415 {
		t.Errorf("got %d", w.Code)
	}
}

func TestGate(t *testing.T) {
	e := setup(t)
	routes := []struct{ method, path, body string }{
		{"GET", "/state", ""},
		{"GET", "/files/F1", ""},
		{"POST", "/submit", `{"box":"B3","answer":"TUNA-1500"}`},
		{"GET", "/status", ""},
	}
	for _, r := range routes {
		status, body := e.do("g", false, r.method, r.path, r.body)
		e.expect(403, "STAGE_LOCKED", status, body)
		status, body = e.do("", true, r.method, r.path, r.body)
		e.expect(401, "UNAUTHORIZED", status, body)
	}
	if len(e.completed) != 0 {
		t.Error("completed through a closed gate")
	}
}

func TestLockout(t *testing.T) {
	e := setup(t)
	// ส่งผิดกล่องและตอบผิดนับรวมกัน
	for i, box := range []string{"B1", "B3", "B2", "B3"} {
		status, body := e.submit("l", box, "NOPE")
		if status != 403 || body["attempts_left"] != float64(MaxWrong-i-1) {
			t.Fatalf("try %d: %d %v", i+1, status, body)
		}
	}
	status, body := e.submit("l", "B3", "NOPE")
	e.expect(429, "LOCKED", status, body)
	// คำตอบถูกก็ยังส่งไม่ได้ระหว่างล็อก
	e.advance(59 * time.Second)
	status, body = e.submit("l", "B3", "TUNA-1500")
	e.expect(429, "LOCKED", status, body)
	if body["flag"] != nil {
		t.Error("flag while locked")
	}
	// คนอื่นไม่โดนล็อกด้วย
	status, body = e.submit("other", "B3", "NOPE")
	e.expect(403, "WRONG_ANSWER", status, body)
	e.advance(2 * time.Second)
	status, body = e.submit("l", "B3", "TUNA-1500")
	e.expect(200, Allowed, status, body)
}

func TestLockoutConcurrent(t *testing.T) {
	e := setup(t)
	const n = 30
	var wg sync.WaitGroup
	got := make([]int, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got[i], _ = e.submit("c", "B3", "NOPE")
		}()
	}
	wg.Wait()
	count := map[int]int{}
	for _, s := range got {
		count[s]++
	}
	if count[403] != MaxWrong-1 || count[429] != n-MaxWrong+1 {
		t.Errorf("status counts: %v", count)
	}
}

func TestFlagPerPlayer(t *testing.T) {
	e := setup(t)
	_, a := e.submit("p1", "B3", "TUNA-1500")
	_, b := e.submit("p2", "B3", "TUNA-1500")
	if a["flag"] == nil || b["flag"] == nil || a["flag"] == b["flag"] {
		t.Errorf("flags: %v %v", a["flag"], b["flag"])
	}
}

func TestAuditAndSeed(t *testing.T) {
	e := setup(t)
	e.do("u", true, "GET", "/files/F4", "")
	e.do("u", false, "GET", "/state", "")
	e.submit("u", "B1", "TUNA-1500")
	e.submit("u", "B3", "TUNA-1500")
	var rows []Audit
	if err := e.db.Where("player_id = ?", e.prefix+"u").Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rows {
		got = append(got, fmt.Sprintf("%s %s %s %v", r.Action, r.Target, r.Code, r.Allowed))
	}
	want := []string{
		"read F4 " + ReadLevelTooHigh + " false",
		"access /s3/state STAGE_LOCKED false",
		"submit B1 " + WriteLevelTooLow + " false",
		"submit B3 " + Allowed + " true",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("audit = %q", got)
	}
	var files []File
	var boxes []Box
	e.db.Order("id").Find(&files)
	e.db.Order("id").Find(&boxes)
	a, _ := json.Marshal([]any{files, boxes})
	b, _ := json.Marshal([]any{Files(), Boxes()})
	if string(a) != string(b) {
		t.Errorf("seed differs:\n%s\n%s", a, b)
	}
}

func TestRegisterFailsClosed(t *testing.T) {
	id := func(*gin.Context) (string, bool) { return "", false }
	good := Deps{DB: &gorm.DB{}, FlagSecret: make([]byte, 32), Identify: id}
	for name, breakIt := range map[string]func(*Deps){
		"no DB":        func(d *Deps) { d.DB = nil },
		"no Identify":  func(d *Deps) { d.Identify = nil },
		"short secret": func(d *Deps) { d.FlagSecret = make([]byte, 31) },
	} {
		d := good
		breakIt(&d)
		r := gin.New()
		if Register(r.Group("/s3"), d) == nil || len(r.Routes()) != 0 {
			t.Errorf("%s: accepted", name)
		}
	}
}

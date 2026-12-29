package authz

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"cpectf/stage3/policy"
)

const skipMessage = "SKIPPED: TEST_DATABASE_URL is not set, so NO HTTP/PostgreSQL integration test ran"

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	if os.Getenv("TEST_DATABASE_URL") == "" {
		fmt.Fprintf(os.Stderr, "\n!!!!!!!!\n!! %s\n!!!!!!!!\n\n", skipMessage)
	}
	os.Exit(m.Run())
}

var testSecret = []byte("test-secret-test-secret-test-secret")

func open(t *testing.T, dsn string) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(25)
	t.Cleanup(func() { pool.Close() })
	return db
}

// testDB gives each test its own schema and drops it afterwards.
func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip(skipMessage)
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Scheme == "" {
		t.Fatal("TEST_DATABASE_URL must be a postgres:// URL")
	}
	raw := make([]byte, 6)
	rand.Read(raw)
	schema := "stage3_test_" + hex.EncodeToString(raw)

	admin := open(t, dsn)
	if err := admin.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() { admin.Exec("DROP SCHEMA " + schema + " CASCADE") })

	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return open(t, u.String())
}

type app struct {
	t         *testing.T
	db        *gorm.DB
	engine    *gin.Engine
	completed atomic.Int32
	failNext  atomic.Bool
}

// identify trusts test headers: X-Player is the id, X-Locked means stage 2 not passed.
func identify(c *gin.Context) (Player, error) {
	id := c.GetHeader("X-Player")
	if id == "" {
		return Player{}, errors.New("anonymous")
	}
	return Player{ID: id, Stage2Passed: c.GetHeader("X-Locked") == ""}, nil
}

func newApp(t *testing.T) *app {
	t.Helper()
	a := &app{t: t, db: testDB(t), engine: gin.New()}
	err := Register(a.engine.Group("/s3"), Deps{
		DB: a.db, FlagSecret: testSecret, FlagPrefix: "CPECTF", Identify: identify,
		OnComplete: func(context.Context, string) error {
			if a.failNext.Swap(false) {
				return errors.New("scoreboard down: internal-detail")
			}
			a.completed.Add(1)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

type reply struct {
	status int
	raw    string
	body   map[string]any
}

func (a *app) send(player, method, path, body string, headers ...string) reply {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, "/s3"+path, reader)
	if player != "" {
		req.Header.Set("X-Player", player)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	a.engine.ServeHTTP(w, req)
	out := reply{status: w.Code, raw: w.Body.String()}
	_ = json.Unmarshal(w.Body.Bytes(), &out.body)
	return out
}

func (a *app) get(player, path string) reply { return a.send(player, "GET", path, "") }

func (a *app) post(player, path, body string) reply { return a.send(player, "POST", path, body) }

func (a *app) expect(r reply, status int, code string) reply {
	a.t.Helper()
	if r.status != status || (code != "" && r.body["code"] != code) {
		a.t.Fatalf("got %d %s, want %d %s", r.status, r.raw, status, code)
	}
	return r
}

type step struct{ path, body string }

// setup gets courier and visitor ready to declassify F4 (courier still active).
var setup = []step{
	{"/role", `{"role":"courier"}`},
	{"/take", `{"from":"auditor","right":"t","object":"keeper"}`},
	{"/take", `{"from":"keeper","right":"r","object":"F4"}`},
	{"/take", `{"from":"auditor","right":"d","object":"F4"}`},
	{"/grant", `{"to":"visitor","right":"d","object":"F4"}`},
}

var finish = []step{
	{"/declassify", `{"file":"F4"}`},
	{"/role", `{"role":"visitor"}`},
	{"/declassify", `{"file":"F4"}`},
	{"/role", `{"role":"courier"}`},
}

func (a *app) run(player string, steps []step) {
	a.t.Helper()
	for _, s := range steps {
		a.expect(a.post(player, s.path, s.body), 200, "ALLOW")
	}
}

// solve plays the 10 moves and returns the flag.
func (a *app) solve(player string) string {
	a.t.Helper()
	a.run(player, setup)
	a.run(player, finish)
	r := a.expect(a.get(player, "/files/F4"), 200, "ALLOW")
	flag, _ := r.body["flag"].(string)
	if !strings.HasPrefix(flag, "CPECTF{") {
		a.t.Fatalf("no flag in %s", r.raw)
	}
	return flag
}

func flagBody(flag string) string {
	b, _ := json.Marshal(map[string]string{"flag": flag})
	return string(b)
}

func (a *app) count(model any, where string, args ...any) int64 {
	a.t.Helper()
	var n int64
	if err := a.db.Model(model).Where(where, args...).Count(&n).Error; err != nil {
		a.t.Fatal(err)
	}
	return n
}

func (a *app) level(player, file string) int {
	a.t.Helper()
	var row fileStateRow
	if err := a.db.Where("player_id = ? AND file_id = ?", player, file).Take(&row).Error; err != nil {
		a.t.Fatal(err)
	}
	return row.Level
}

func TestFullSolveOverHTTP(t *testing.T) {
	a := newApp(t)
	flag := a.solve("alice")
	a.expect(a.post("alice", "/flag", flagBody("CPECTF{wrong}")), 403, "FLAG_WRONG")
	a.expect(a.post("alice", "/flag", flagBody(flag)), 200, "ALLOW")
	a.expect(a.post("alice", "/flag", flagBody(flag)), 200, "ALLOW")
	if n := a.completed.Load(); n != 1 {
		t.Fatalf("OnComplete called %d times", n)
	}
	if st := a.get("alice", "/state"); st.body["completed"] != true {
		t.Fatalf("not completed: %s", st.raw)
	}
}

func TestOnCompleteFailureRollsBack(t *testing.T) {
	a := newApp(t)
	flag := a.solve("alice")
	a.failNext.Store(true)
	r := a.expect(a.post("alice", "/flag", flagBody(flag)), 500, "INTERNAL")
	if strings.Contains(r.raw, "internal-detail") || strings.Contains(r.raw, "scoreboard") {
		t.Fatalf("internal error leaked: %s", r.raw)
	}
	if st := a.get("alice", "/state"); st.body["completed"] != false {
		t.Fatal("completed despite OnComplete failure")
	}
	a.expect(a.post("alice", "/flag", flagBody(flag)), 200, "ALLOW")
	if a.completed.Load() != 1 {
		t.Fatal("OnComplete not called on retry")
	}
}

func TestDatabaseErrorsDoNotLeak(t *testing.T) {
	a := newApp(t)
	a.expect(a.get("alice", "/state"), 200, "")
	if err := a.db.Exec("DROP TABLE stage3_rights").Error; err != nil {
		t.Fatal(err)
	}
	r := a.expect(a.get("alice", "/state"), 500, "INTERNAL")
	if strings.Contains(r.raw, "stage3_") || strings.Contains(r.raw, "SQL") {
		t.Fatalf("leaked: %s", r.raw)
	}
}

var everyRoute = [][3]string{
	{"GET", "/state", ""}, {"POST", "/role", `{"role":"courier"}`}, {"GET", "/files/F1", ""},
	{"POST", "/take", `{}`}, {"POST", "/grant", `{}`}, {"POST", "/declassify", `{}`},
	{"GET", "/logs", ""}, {"POST", "/reset", `{}`}, {"POST", "/flag", `{}`},
}

func TestEveryRouteIsGated(t *testing.T) {
	a := newApp(t)
	for _, route := range everyRoute {
		a.expect(a.send("", route[0], route[1], route[2]), 401, "UNAUTHORIZED")
		a.expect(a.send("alice", route[0], route[1], route[2], "X-Locked", "1"), 403, "STAGE_LOCKED")
	}
	if n := a.count(&gameRow{}, "1 = 1"); n != 0 {
		t.Fatalf("blocked requests created %d games", n)
	}
}

func TestClientCannotChooseRoleOrClearance(t *testing.T) {
	a := newApp(t)
	for _, c := range []step{
		{"/role", `{"role":"courier","clearance":3}`},
		{"/take", `{"from":"auditor","right":"d","object":"F4","activeRole":"courier"}`},
		{"/declassify", `{"file":"F4","role":"auditor"}`},
		{"/declassify", `{"file":"F4","level":0}`},
		{"/reset", `{"clearance":3}`},
		{"/role", `{"role":"courier"}{"role":"keeper"}`},
		{"/role", `{"role":`},
		{"/role", `[]`},
	} {
		a.expect(a.post("alice", c.path, c.body), 400, "INVALID_INPUT")
	}
	a.expect(a.post("alice", "/role", `{"role":"keeper"}`), 403, "ROLE_NOT_ASSIGNED")
	a.expect(a.post("alice", "/role", `{"role":"root"}`), 400, "INVALID_INPUT")
	a.expect(a.send("alice", "GET", "/files/F4?role=keeper&clearance=3", "", "X-Role", "keeper", "X-Clearance", "3"), 403, "MATRIX_NO_RIGHT")
	a.expect(a.get("alice", "/files/F9"), 404, "INVALID_INPUT")
	a.expect(a.post("alice", "/role", `{"role":"`+strings.Repeat("a", 5000)+`"}`), 413, "BODY_TOO_LARGE")
	a.expect(a.send("alice", "POST", "/reset", `{}`, "Content-Type", "text/plain"), 415, "INVALID_INPUT")
	// A hostile file id must not break auditing.
	a.expect(a.get("alice", "/files/%00%ff"+strings.Repeat("x", 300)), 404, "INVALID_INPUT")
	if st := a.get("alice", "/state"); st.body["activeRole"] != "visitor" || st.body["clearance"] != float64(1) {
		t.Fatalf("state changed: %s", st.raw)
	}
}

func TestPlayersAreIsolated(t *testing.T) {
	a := newApp(t)
	before := a.expect(a.get("bob", "/state"), 200, "").raw
	a.solve("alice")
	if after := a.get("bob", "/state").raw; after != before {
		t.Fatalf("bob changed:\n%s\n%s", before, after)
	}
	a.expect(a.get("bob", "/files/F4"), 403, "MATRIX_NO_RIGHT")
	if logs := a.get("bob", "/logs").raw; strings.Contains(logs, `"take"`) {
		t.Fatalf("bob sees alice's log: %s", logs)
	}
}

func TestFlagRequiresOwnReadAndOwnFlag(t *testing.T) {
	a := newApp(t)
	// Even the correct flag is refused before F4 was read.
	bobFlag := flagFor(testSecret, "CPECTF", "bob")
	a.expect(a.post("bob", "/flag", flagBody(bobFlag)), 403, "FLAG_NOT_READ")

	aliceFlag := a.solve("alice")
	a.solve("bob")
	a.expect(a.post("bob", "/flag", flagBody(aliceFlag)), 403, "FLAG_WRONG")
	if a.completed.Load() != 0 {
		t.Fatal("completed with another player's flag")
	}
	a.expect(a.post("bob", "/flag", flagBody(bobFlag)), 200, "ALLOW")
}

func TestConcurrentFirstRequestsCreateOneGame(t *testing.T) {
	a := newApp(t)
	const n = 20
	var wg sync.WaitGroup
	start := make(chan struct{})
	replies := make([]reply, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			replies[i] = a.get("carol", "/state")
		}()
	}
	close(start)
	wg.Wait()
	for _, r := range replies {
		a.expect(r, 200, "")
	}
	for name, got := range map[string]int64{
		"games":  a.count(&gameRow{}, "player_id = ?", "carol"),
		"rights": a.count(&rightRow{}, "player_id = ?", "carol"),
		"files":  a.count(&fileStateRow{}, "player_id = ?", "carol"),
	} {
		want := map[string]int64{"games": 1, "rights": int64(len(policy.InitialRights())), "files": 5}[name]
		if got != want {
			t.Errorf("%s = %d, want %d", name, got, want)
		}
	}
}

func TestConcurrentDeclassifyLowersOneLevel(t *testing.T) {
	a := newApp(t)
	a.run("dave", setup)
	const n = 20
	var wg sync.WaitGroup
	var allowed, fourEyes atomic.Int32
	start := make(chan struct{})
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			r := a.post("dave", "/declassify", `{"file":"F4"}`)
			switch r.body["code"] {
			case "ALLOW":
				allowed.Add(1)
			case "FOUR_EYES":
				fourEyes.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	if allowed.Load() != 1 || fourEyes.Load() != n-1 {
		t.Fatalf("allowed=%d fourEyes=%d", allowed.Load(), fourEyes.Load())
	}
	if got := a.level("dave", "F4"); got != 2 {
		t.Fatalf("F4 level = %d, want 2", got)
	}
}

func TestResetRestoresStartAndKeepsHistory(t *testing.T) {
	a := newApp(t)
	fresh := a.get("erin", "/state").body
	flag := a.solve("erin")
	a.expect(a.post("erin", "/flag", flagBody(flag)), 200, "ALLOW")
	before := a.count(&auditRow{}, "player_id = ?", "erin")

	a.expect(a.post("erin", "/reset", `{}`), 200, "ALLOW")

	st := a.get("erin", "/state")
	fresh["completed"] = true
	want, _ := json.Marshal(fresh)
	got, _ := json.Marshal(st.body)
	if string(got) != string(want) {
		t.Fatalf("after reset:\n%s\nwant:\n%s", got, want)
	}
	if after := a.count(&auditRow{}, "player_id = ?", "erin"); after != before+1 {
		t.Fatalf("audit rows %d -> %d", before, after)
	}
	a.expect(a.get("erin", "/files/F4"), 403, "")
	// The earlier read is still remembered, and completion happens only once.
	a.expect(a.post("erin", "/flag", flagBody(flag)), 200, "ALLOW")
	if a.completed.Load() != 1 {
		t.Fatalf("OnComplete called %d times", a.completed.Load())
	}
}

func TestAuditHasDenialsAndLogsAreLimited(t *testing.T) {
	a := newApp(t)
	a.expect(a.get("frank", "/files/F4"), 403, "MATRIX_NO_RIGHT")
	a.expect(a.post("frank", "/declassify", `{"file":"F4"}`), 403, "MATRIX_NO_RIGHT")
	a.expect(a.post("frank", "/role", `{"role":"auditor"}`), 403, "ROLE_NOT_ASSIGNED")
	if n := a.count(&auditRow{}, "player_id = ? AND allowed = ?", "frank", false); n != 3 {
		t.Fatalf("denials in audit = %d", n)
	}
	for range 60 {
		a.get("frank", "/files/F1")
	}
	logs, _ := a.get("frank", "/logs").body["logs"].([]any)
	if len(logs) != 50 {
		t.Fatalf("logs = %d, want 50", len(logs))
	}
	first := logs[0].(map[string]any)
	last := logs[49].(map[string]any)
	if first["id"].(float64) <= last["id"].(float64) {
		t.Fatal("logs are not newest first")
	}
}

func TestFlagNeverStoredOrListed(t *testing.T) {
	a := newApp(t)
	flag := a.solve("gina")
	a.expect(a.post("gina", "/flag", flagBody(flag)), 200, "ALLOW")
	secretPart := strings.TrimSuffix(strings.TrimPrefix(flag, "CPECTF{"), "}")

	haystack := a.get("gina", "/state").raw + a.get("gina", "/logs").raw
	for _, table := range []string{"stage3_games", "stage3_rights", "stage3_file_states", "stage3_audit_logs"} {
		var rows []string
		if err := a.db.Raw("SELECT row_to_json(t)::text FROM " + table + " t").Scan(&rows).Error; err != nil {
			t.Fatal(err)
		}
		if len(rows) == 0 {
			t.Fatalf("%s is empty, the check would prove nothing", table)
		}
		haystack += strings.Join(rows, "\n")
	}
	if strings.Contains(haystack, secretPart) {
		t.Fatal("flag found in /state, /logs or the database")
	}
}

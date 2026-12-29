package authz

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"cpectf/stage3/policy"
)

const (
	maxBody   = 4 << 10
	playerKey = "stage3.playerID"

	codeUnauthorized = "UNAUTHORIZED"
	codeStageLocked  = "STAGE_LOCKED"
	codeInternal     = "INTERNAL"
	codeTooLarge     = "BODY_TOO_LARGE"
	ruleFlagNotRead  = "FLAG_NOT_READ"
	ruleFlagWrong    = "FLAG_WRONG"
)

type handlers struct {
	svc  *service
	deps Deps
}

func (h *handlers) routes(rg *gin.RouterGroup) {
	g := rg.Group("", gin.CustomRecovery(func(c *gin.Context, _ any) {
		fail(c, http.StatusInternalServerError, codeInternal, "เกิดข้อผิดพลาดภายในระบบ")
	}), h.gate)
	g.GET("/state", h.state)
	g.POST("/role", h.role)
	g.GET("/files/:id", h.file)
	g.POST("/take", h.take)
	g.POST("/grant", h.grant)
	g.POST("/declassify", h.declassify)
	g.GET("/logs", h.logs)
	g.POST("/reset", h.reset)
	g.POST("/flag", h.flag)
}

func fail(c *gin.Context, status int, code, reason string) {
	c.AbortWithStatusJSON(status, gin.H{"code": code, "reason": reason})
}

// internal hides the cause from the client and logs it on the server.
func internal(c *gin.Context, err error) {
	log.Printf("stage3: %s %s: %v", c.Request.Method, c.FullPath(), err)
	fail(c, http.StatusInternalServerError, codeInternal, "เกิดข้อผิดพลาดภายในระบบ")
}

// gate is the single access check of every route.
func (h *handlers) gate(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	p, err := h.deps.Identify(c)
	if err != nil || p.ID == "" || len(p.ID) > 128 {
		fail(c, http.StatusUnauthorized, codeUnauthorized, "กรุณาเข้าสู่ระบบก่อน")
		return
	}
	if !p.Stage2Passed {
		fail(c, http.StatusForbidden, codeStageLocked, "ต้องผ่านด่าน 2 ก่อนจึงจะเข้าด่านนี้ได้")
		return
	}
	c.Set(playerKey, p.ID)
	c.Next()
}

// bind accepts one small JSON object with known fields only.
// Requiring the JSON content type also stops plain cross-site form posts.
func bind(c *gin.Context, dst any) bool {
	if mt, _, err := mime.ParseMediaType(c.GetHeader("Content-Type")); err != nil || mt != "application/json" {
		fail(c, http.StatusUnsupportedMediaType, policy.RuleInvalidInput, "ต้องส่งข้อมูลแบบ application/json")
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, maxBody))
	dec.DisallowUnknownFields()
	err := dec.Decode(dst)
	if err == nil {
		// Nothing may follow the object.
		if _, next := dec.Token(); next != io.EOF {
			err = errors.New("trailing data")
			if next != nil {
				err = next
			}
		}
	}
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		fail(c, http.StatusRequestEntityTooLarge, codeTooLarge, "ข้อมูลคำขอใหญ่เกินไป")
		return false
	case err != nil:
		fail(c, http.StatusBadRequest, policy.RuleInvalidInput, "ข้อมูล JSON ไม่ถูกต้อง")
		return false
	}
	return true
}

// respond maps a decision to HTTP: allow 200, bad value 400, deny 403.
func respond(c *gin.Context, d policy.Decision) {
	switch {
	case d.Allowed:
		c.JSON(http.StatusOK, gin.H{"code": d.Rule, "reason": d.Reason})
	case d.Rule == policy.RuleInvalidInput:
		fail(c, http.StatusBadRequest, d.Rule, d.Reason)
	default:
		fail(c, http.StatusForbidden, d.Rule, d.Reason)
	}
}

func (h *handlers) apply(c *gin.Context, action, detail string, move policy.Move) {
	d, err := h.svc.apply(c.Request.Context(), c.GetString(playerKey), action, detail, move)
	if err != nil {
		internal(c, err)
		return
	}
	respond(c, d)
}

type cellDTO struct {
	Right  string `json:"right"`
	Object string `json:"object"`
	Gained bool   `json:"gained"` // not in the initial matrix
}

type fileDTO struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Level int    `json:"level"`
	Label string `json:"label"`
}

type stateDTO struct {
	ActiveRole     string               `json:"activeRole"`
	AssignedRoles  []string             `json:"assignedRoles"`
	Roles          []string             `json:"roles"`
	Clearance      int                  `json:"clearance"`
	ClearanceLabel string               `json:"clearanceLabel"`
	Files          []fileDTO            `json:"files"`
	Matrix         map[string][]cellDTO `json:"matrix"`
	Completed      bool                 `json:"completed"`
}

func (h *handlers) state(c *gin.Context) {
	var out stateDTO
	err := h.svc.withGame(c.Request.Context(), c.GetString(playerKey), func(_ *gorm.DB, g *game) error {
		out = stateDTO{
			ActiveRole:     g.state.Active.String(),
			Clearance:      int(policy.PlayerClearance),
			ClearanceLabel: policy.PlayerClearance.String(),
			Matrix:         map[string][]cellDTO{},
			Completed:      g.row.CompletedAt != nil,
		}
		for _, r := range policy.AssignedRoles() {
			out.AssignedRoles = append(out.AssignedRoles, r.String())
		}
		for _, r := range policy.Roles() {
			out.Roles = append(out.Roles, r.String())
			out.Matrix[r.String()] = []cellDTO{}
		}
		for _, f := range policy.Files() {
			fs, _ := g.state.File(f)
			out.Files = append(out.Files, fileDTO{f.String(), fileContents[f].Name, int(fs.Level), fs.Level.String()})
		}
		initial := policy.InitialState().Rights
		for _, cell := range g.state.Rights.Cells() {
			row := cell.Role.String()
			out.Matrix[row] = append(out.Matrix[row], cellDTO{cell.Right.String(), cell.Object.String(), !initial.Has(cell)})
		}
		return nil
	})
	if err != nil {
		internal(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *handlers) role(c *gin.Context) {
	var in struct {
		Role string `json:"role"`
	}
	if !bind(c, &in) {
		return
	}
	h.apply(c, "activate", in.Role, policy.Move{Op: policy.OpActivate, Role: policy.ParseRole(in.Role)})
}

func (h *handlers) take(c *gin.Context) {
	var in struct {
		From   string `json:"from"`
		Right  string `json:"right"`
		Object string `json:"object"`
	}
	if !bind(c, &in) {
		return
	}
	h.apply(c, "take", in.From+" "+in.Right+" "+in.Object, policy.Move{
		Op: policy.OpTake, Role: policy.ParseRole(in.From),
		Right: policy.ParseRight(in.Right), Object: policy.ParseObject(in.Object),
	})
}

func (h *handlers) grant(c *gin.Context) {
	var in struct {
		To     string `json:"to"`
		Right  string `json:"right"`
		Object string `json:"object"`
	}
	if !bind(c, &in) {
		return
	}
	h.apply(c, "grant", in.To+" "+in.Right+" "+in.Object, policy.Move{
		Op: policy.OpGrant, Role: policy.ParseRole(in.To),
		Right: policy.ParseRight(in.Right), Object: policy.ParseObject(in.Object),
	})
}

func (h *handlers) declassify(c *gin.Context) {
	var in struct {
		File string `json:"file"`
	}
	if !bind(c, &in) {
		return
	}
	h.apply(c, "declassify", in.File, policy.Move{Op: policy.OpDeclassify, Object: policy.ParseObject(in.File)})
}

func (h *handlers) file(c *gin.Context) {
	id := c.Param("id")
	file := policy.ParseObject(id)
	playerID := c.GetString(playerKey)
	d, level, err := h.svc.read(c.Request.Context(), playerID, id, file)
	switch {
	case err != nil:
		internal(c, err)
	case !file.IsFile():
		fail(c, http.StatusNotFound, policy.RuleInvalidInput, "ไม่พบแฟ้มนี้")
	case !d.Allowed:
		respond(c, d)
	default:
		out := gin.H{
			"id": file.String(), "name": fileContents[file].Name, "content": fileContents[file].Text,
			"level": int(level), "code": d.Rule, "reason": d.Reason,
		}
		// The flag exists only here, after the policy allowed the read.
		if file == policy.F4 {
			out["flag"] = flagFor(h.deps.FlagSecret, h.deps.FlagPrefix, playerID)
		}
		c.JSON(http.StatusOK, out)
	}
}

func (h *handlers) logs(c *gin.Context) {
	rows, err := h.svc.logs(c.Request.Context(), c.GetString(playerKey))
	if err != nil {
		internal(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"logs": rows})
}

func (h *handlers) reset(c *gin.Context) {
	if !bind(c, &struct{}{}) {
		return
	}
	if err := h.svc.reset(c.Request.Context(), c.GetString(playerKey)); err != nil {
		internal(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": policy.RuleAllow, "reason": "เริ่มใหม่เรียบร้อย สมุดบันทึกยังอยู่ครบ"})
}

func (h *handlers) flag(c *gin.Context) {
	var in struct {
		Flag string `json:"flag"`
	}
	if !bind(c, &in) {
		return
	}
	playerID := c.GetString(playerKey)
	want := flagFor(h.deps.FlagSecret, h.deps.FlagPrefix, playerID)
	matches := subtle.ConstantTimeCompare([]byte(in.Flag), []byte(want)) == 1
	d, err := h.svc.submit(c.Request.Context(), playerID, matches, h.deps.OnComplete)
	if err != nil {
		internal(c, err)
		return
	}
	respond(c, d)
}

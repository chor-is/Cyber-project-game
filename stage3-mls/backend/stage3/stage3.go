package stage3

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"math"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	MaxWrong = 5
	LockFor  = time.Minute
)

// Deps คือสิ่งที่เว็บกลางของทีมต้องส่งให้ด่านนี้
type Deps struct {
	DB         *gorm.DB
	FlagSecret []byte // อย่างน้อย 32 ไบต์
	FlagPrefix string // ว่าง = CPECTF

	// Identify บอกว่าคำขอนี้เป็นของใคร และผ่านด่าน 2 แล้วหรือยัง
	// playerID ว่าง = ยังไม่ได้ล็อกอิน
	Identify func(c *gin.Context) (playerID string, stage2Passed bool)

	// OnComplete ถูกเรียกครั้งเดียวต่อผู้เล่น เมื่อผ่านด่าน 3 (ไม่ใส่ก็ได้)
	OnComplete func(playerID string)

	Now func() time.Time // ใช้ในเทสต์ ว่าง = time.Now
}

type server struct{ Deps }

// Register ติดตั้งด่าน 3 ลงใน router group ของเว็บกลาง
func Register(rg *gin.RouterGroup, d Deps) error {
	if d.DB == nil || d.Identify == nil {
		return errors.New("stage3: DB and Identify are required")
	}
	if len(d.FlagSecret) < 32 {
		return errors.New("stage3: FlagSecret must be at least 32 bytes")
	}
	if d.FlagPrefix == "" {
		d.FlagPrefix = "CPECTF"
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if err := migrate(d.DB); err != nil {
		return err
	}
	s := &server{d}
	g := rg.Group("", s.gate)
	g.GET("/state", s.state)
	g.GET("/files/:id", s.readFile)
	g.POST("/submit", s.submit)
	g.GET("/status", s.status)
	return nil
}

func fail(c *gin.Context, status int, code, reason string) {
	c.AbortWithStatusJSON(status, gin.H{"code": code, "reason": reason})
}

// internal ไม่บอกสาเหตุให้ผู้เล่น แต่บันทึกไว้ฝั่ง server
func internal(c *gin.Context, err error) {
	log.Printf("stage3: %s %s: %v", c.Request.Method, c.FullPath(), err)
	fail(c, http.StatusInternalServerError, "INTERNAL", "เกิดข้อผิดพลาดภายในระบบ")
}

// gate ตรวจทุกคำขอ: ต้องรู้ว่าเป็นใคร และต้องผ่านด่าน 2 แล้ว
func (s *server) gate(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	player, passed := s.Identify(c)
	status, code, reason := 0, "", ""
	switch {
	case player == "":
		status, code, reason = http.StatusUnauthorized, "UNAUTHORIZED", "กรุณาเข้าสู่ระบบก่อน"
	case !passed:
		status, code, reason = http.StatusForbidden, "STAGE_LOCKED", "ต้องผ่านด่าน 2 ก่อน"
	default:
		c.Set("player", player)
		return
	}
	if err := audit(s.DB.WithContext(c), player, "access", c.FullPath(), code); err != nil {
		internal(c, err)
		return
	}
	fail(c, status, code, reason)
}

// state ส่งเฉพาะข้อมูลกำกับของแฟ้มและกล่อง ไม่ส่งเนื้อหา
func (s *server) state(c *gin.Context) {
	db := s.DB.WithContext(c)
	var files []File
	var boxes []Box
	if err := db.Order("id").Find(&files).Error; err != nil {
		internal(c, err)
		return
	}
	if err := db.Order("id").Find(&boxes).Error; err != nil {
		internal(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"you": Player(), "files": files, "boxes": boxes})
}

var reasons = map[string]string{
	ReadLevelTooHigh:     "ระดับของแฟ้มสูงกว่าคุณ",
	ReadMissingCategory:  "คุณไม่มีหมวดของแฟ้มนี้",
	WriteLevelTooLow:     "กล่องอยู่ชั้นต่ำกว่า ข้อมูลจะไหลลง",
	WriteMissingCategory: "กล่องไม่มีหมวดของคุณครบ",
}

func (s *server) readFile(c *gin.Context) {
	db := s.DB.WithContext(c)
	var f File
	err := db.First(&f, "id = ?", c.Param("id")).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		fail(c, http.StatusNotFound, "NOT_FOUND", "ไม่มีแฟ้มนี้")
		return
	}
	if err != nil {
		internal(c, err)
		return
	}
	code := CanRead(Player(), f.Object)
	// บันทึกไม่ได้ = ไม่ส่งเนื้อหา
	if err := audit(db, c.GetString("player"), "read", f.ID, code); err != nil {
		internal(c, err)
		return
	}
	if code != Allowed {
		fail(c, http.StatusForbidden, code, reasons[code])
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": f.ID, "name": f.Name, "content": f.Content})
}

// flag สร้างแฟลกเฉพาะคนจาก secret ฝั่ง server ไม่ต้องเก็บลงฐานข้อมูล
func (s *server) flag(player string) string {
	m := hmac.New(sha256.New, s.FlagSecret)
	m.Write([]byte("stage3-mls:" + player))
	return s.FlagPrefix + "{" + hex.EncodeToString(m.Sum(nil)[:16]) + "}"
}

func retryAfter(until *time.Time, now time.Time) int {
	if until == nil || !until.After(now) {
		return 0
	}
	return int(math.Ceil(until.Sub(now).Seconds()))
}

// submit: ตรวจล็อก -> ตรวจสิทธิ์เขียน -> ตรวจคำตอบ -> ปล่อยแฟลก
func (s *server) submit(c *gin.Context) {
	// รับเฉพาะ JSON กันฟอร์มจากเว็บอื่นยิงข้ามมา
	if mt, _, err := mime.ParseMediaType(c.GetHeader("Content-Type")); err != nil || mt != "application/json" {
		fail(c, http.StatusUnsupportedMediaType, "INVALID_INPUT", "ต้องส่งแบบ application/json")
		return
	}
	var req struct {
		Box    string `json:"box"`
		Answer string `json:"answer"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<10)
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "INVALID_INPUT", "ข้อมูล JSON ไม่ถูกต้อง")
		return
	}
	given := strings.ToUpper(strings.TrimSpace(req.Answer))
	if req.Box == "" || given == "" {
		fail(c, http.StatusBadRequest, "INVALID_INPUT", "ต้องเลือกกล่องและเขียนข้อเสนอ")
		return
	}

	player := c.GetString("player")
	var (
		status  int
		body    gin.H
		firstOK bool
	)
	// ทุกอย่างอยู่ใน transaction เดียว ถ้าบันทึกไม่สำเร็จจะไม่ส่งแฟลก
	err := s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		var box Box
		err := tx.First(&box, "id = ?", req.Box).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			status, body = http.StatusNotFound, gin.H{"code": "NOT_FOUND", "reason": "ไม่มีกล่องนี้"}
			return nil
		}
		if err != nil {
			return err
		}
		p, err := lockProgress(tx, player)
		if err != nil {
			return err
		}
		now := s.Now()

		var code string
		if wait := retryAfter(p.LockedUntil, now); p.CompletedAt == nil && wait > 0 {
			code = "LOCKED"
			status, body = http.StatusTooManyRequests, gin.H{"code": code, "reason": "ตอบผิดครบกำหนด รอสักครู่", "retry_after_seconds": wait}
		} else {
			code = CanWrite(Player(), box.Object)
			reason := reasons[code]
			if code == Allowed && given != answer {
				code, reason = "WRONG_ANSWER", "ข้อเสนอไม่ตรงใจท่าน"
			}
			switch {
			case code == Allowed:
				if p.CompletedAt == nil {
					p.CompletedAt, p.WrongCount, p.LockedUntil, firstOK = &now, 0, nil, true
				}
				status, body = http.StatusOK, gin.H{"code": code, "completed": true, "flag": s.flag(player)}
			case p.CompletedAt != nil: // จบเกมแล้ว ไม่นับผิดอีก
				status, body = http.StatusForbidden, gin.H{"code": code, "reason": reason}
			default:
				p.WrongCount++
				status, body = http.StatusForbidden, gin.H{"code": code, "reason": reason, "attempts_left": MaxWrong - p.WrongCount}
				if p.WrongCount >= MaxWrong {
					until := now.Add(LockFor)
					p.WrongCount, p.LockedUntil = 0, &until
					status = http.StatusTooManyRequests
					body = gin.H{"code": "LOCKED", "reason": reason, "retry_after_seconds": int(LockFor.Seconds())}
				}
			}
			if err := tx.Save(&p).Error; err != nil {
				return err
			}
		}
		return audit(tx, player, "submit", box.ID, code)
	})
	if err != nil {
		internal(c, err)
		return
	}
	if firstOK && s.OnComplete != nil {
		s.OnComplete(player)
	}
	c.JSON(status, body)
}

func (s *server) status(c *gin.Context) {
	player := c.GetString("player")
	p := Progress{}
	// ยังไม่เคยส่งคำตอบ = ไม่มีแถว ใช้ค่าเริ่มต้น
	if err := s.DB.WithContext(c).Limit(1).Find(&p, "player_id = ?", player).Error; err != nil {
		internal(c, err)
		return
	}
	body := gin.H{
		"completed":           p.CompletedAt != nil,
		"attempts_left":       MaxWrong - p.WrongCount,
		"retry_after_seconds": retryAfter(p.LockedUntil, s.Now()),
	}
	if p.CompletedAt != nil {
		body["flag"] = s.flag(player)
	}
	c.JSON(http.StatusOK, body)
}

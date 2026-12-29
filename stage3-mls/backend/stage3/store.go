package stage3

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ตารางในฐานข้อมูล (ขึ้นต้น stage3_ เพื่อไม่ชนกับตารางของเว็บกลาง)

func (File) TableName() string { return "stage3_files" }
func (Box) TableName() string  { return "stage3_boxes" }

// Progress คือความคืบหน้าของผู้เล่นหนึ่งคน
type Progress struct {
	PlayerID    string `gorm:"primaryKey"`
	WrongCount  int
	LockedUntil *time.Time
	CompletedAt *time.Time
}

func (Progress) TableName() string { return "stage3_progress" }

// Audit คือบันทึกการตัดสินทุกครั้ง (ไม่เก็บคำตอบและแฟลก)
type Audit struct {
	ID        uint   `gorm:"primaryKey"`
	PlayerID  string `gorm:"index"`
	Action    string // access, read, submit
	Target    string // รหัสแฟ้มหรือกล่อง
	Allowed   bool
	Code      string
	CreatedAt time.Time
}

func (Audit) TableName() string { return "stage3_audit" }

// migrate สร้างตาราง แล้วใส่ตารางสิทธิ์จาก policy.go ลงฐานข้อมูล
func migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(&File{}, &Box{}, &Progress{}, &Audit{}); err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		files, boxes := Files(), Boxes()
		upsert := clause.OnConflict{UpdateAll: true}
		if err := tx.Clauses(upsert).Create(&files).Error; err != nil {
			return err
		}
		if err := tx.Clauses(upsert).Create(&boxes).Error; err != nil {
			return err
		}
		// ลบแถวเก่าที่ไม่มีใน policy.go แล้ว
		var fileIDs, boxIDs []string
		for _, f := range files {
			fileIDs = append(fileIDs, f.ID)
		}
		for _, b := range boxes {
			boxIDs = append(boxIDs, b.ID)
		}
		if err := tx.Where("id NOT IN ?", fileIDs).Delete(&File{}).Error; err != nil {
			return err
		}
		return tx.Where("id NOT IN ?", boxIDs).Delete(&Box{}).Error
	})
}

func audit(db *gorm.DB, player, action, target, code string) error {
	return db.Create(&Audit{PlayerID: player, Action: action, Target: target, Allowed: code == Allowed, Code: code}).Error
}

// lockProgress อ่านแถวของผู้เล่นแบบล็อกแถว (SELECT ... FOR UPDATE)
// คำขอที่ยิงพร้อมกันของผู้เล่นคนเดียวจึงต้องเข้าคิว นับจำนวนตอบผิดไม่พลาด
func lockProgress(tx *gorm.DB, player string) (Progress, error) {
	p := Progress{PlayerID: player}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&p).Error; err != nil {
		return p, err
	}
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&p, "player_id = ?", player).Error
	return p, err
}

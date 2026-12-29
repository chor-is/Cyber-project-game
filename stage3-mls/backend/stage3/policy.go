// Package stage3 คือด่าน 3 (Authorization) ตรวจสิทธิ์ฝั่ง server แล้วจึงปล่อยแฟลก
package stage3

import "slices"

// ไฟล์นี้คือที่เก็บตารางสิทธิ์ "ที่เดียว" ของด่าน
// ทั้งการตรวจสิทธิ์และการใส่ข้อมูลลงฐานข้อมูลใช้ค่าจากที่นี่

// Subject คือผู้เล่น (ผู้ขอใช้สิทธิ์)
type Subject struct {
	Level      int      `json:"level"`
	Categories []string `json:"categories"`
}

// Object คือแฟ้มหรือกล่อง (สิ่งที่ถูกขอใช้)
type Object struct {
	ID         string   `json:"id" gorm:"primaryKey"`
	Name       string   `json:"name"`
	Level      int      `json:"level"`
	Categories []string `json:"categories" gorm:"serializer:json"`
}

type File struct {
	Object
	Content string `json:"-"` // ส่งให้ผู้เล่นเฉพาะเมื่อผ่านกฎการอ่าน
}

type Box struct {
	Object
}

// Player คือระดับและหมวดของผู้เล่นทุกคนในด่านนี้
func Player() Subject {
	return Subject{Level: 2, Categories: []string{"อาหาร", "นอน"}}
}

func Files() []File {
	return []File{
		{Object{"F1", "ขนมที่ท่านแพ้ทาง", 1, []string{"อาหาร"}}, "ท่านแพ้ทางขนมรส TUNA"},
		{Object{"F2", "ตารางตื่นนอน", 2, []string{"นอน"}}, "ท่านตื่นเวลา 1500 เท่านั้น"},
		{Object{"F3", "งบทูน่า", 1, []string{"งบ"}}, ""},
		{Object{"F4", "ความฝันของท่าน", 3, []string{"นอน"}}, ""},
		{Object{"F5", "ประกาศทั่วไป", 0, []string{}}, "ข้อเสนอให้เขียนแบบ ขนม-เวลา"},
	}
}

func Boxes() []Box {
	return []Box{
		{Object{"B1", "บอร์ดประกาศ", 0, []string{}}},
		{Object{"B2", "หมอนของท่าน", 3, []string{"นอน"}}},
		{Object{"B3", "โต๊ะทำงานของท่าน", 3, []string{"อาหาร", "นอน", "งบ"}}},
		{Object{"B4", "กลุ่มแชตแมวบ้าน", 1, []string{"อาหาร", "นอน"}}},
	}
}

// answer คือคำตอบของด่าน อยู่ฝั่ง server เท่านั้น
const answer = "TUNA-1500"

// รหัสผลการตัดสิน
const (
	Allowed              = "ALLOWED"
	ReadLevelTooHigh     = "READ_LEVEL_TOO_HIGH"
	ReadMissingCategory  = "READ_MISSING_CATEGORY"
	WriteLevelTooLow     = "WRITE_LEVEL_TOO_LOW"
	WriteMissingCategory = "WRITE_MISSING_CATEGORY"
)

// subset บอกว่าทุกหมวดใน a มีอยู่ใน b
func subset(a, b []string) bool {
	for _, c := range a {
		if !slices.Contains(b, c) {
			return false
		}
	}
	return true
}

// CanRead: ห้ามอ่านขึ้น (no read up)
// อ่านได้เมื่อ ระดับแฟ้ม <= ระดับผู้เล่น และ หมวดแฟ้ม เป็นส่วนหนึ่งของ หมวดผู้เล่น
func CanRead(s Subject, o Object) string {
	if o.Level > s.Level {
		return ReadLevelTooHigh
	}
	if !subset(o.Categories, s.Categories) {
		return ReadMissingCategory
	}
	return Allowed
}

// CanWrite: ห้ามเขียนลง (no write down)
// ส่งได้เมื่อ ระดับกล่อง >= ระดับผู้เล่น และ หมวดผู้เล่น เป็นส่วนหนึ่งของ หมวดกล่อง
func CanWrite(s Subject, o Object) string {
	if o.Level < s.Level {
		return WriteLevelTooLow
	}
	if !subset(s.Categories, o.Categories) {
		return WriteMissingCategory
	}
	return Allowed
}

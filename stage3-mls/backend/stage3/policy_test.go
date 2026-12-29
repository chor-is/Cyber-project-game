package stage3

import "testing"

// ทุกแฟ้มและทุกกล่อง (ไม่ต้องใช้ฐานข้อมูล)
func TestEveryDecision(t *testing.T) {
	read := map[string]string{
		"F1": Allowed,
		"F2": Allowed,
		"F3": ReadMissingCategory,
		"F4": ReadLevelTooHigh,
		"F5": Allowed,
	}
	write := map[string]string{
		"B1": WriteLevelTooLow,
		"B2": WriteMissingCategory,
		"B3": Allowed,
		"B4": WriteLevelTooLow,
	}
	if len(Files()) != len(read) || len(Boxes()) != len(write) {
		t.Fatal("expectation table does not cover every file and box")
	}
	for _, f := range Files() {
		if got := CanRead(Player(), f.Object); got != read[f.ID] {
			t.Errorf("read %s = %s, want %s", f.ID, got, read[f.ID])
		}
	}
	for _, b := range Boxes() {
		if got := CanWrite(Player(), b.Object); got != write[b.ID] {
			t.Errorf("write %s = %s, want %s", b.ID, got, write[b.ID])
		}
	}
}

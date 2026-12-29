package policy

// Rule codes returned in a Decision.
const (
	RuleAllow           = "ALLOW"
	RuleInvalidInput    = "INVALID_INPUT"
	RuleRoleNotAssigned = "ROLE_NOT_ASSIGNED"
	RuleMatrixNoRight   = "MATRIX_NO_RIGHT"
	RuleSourceNoRight   = "SOURCE_LACKS_RIGHT"
	RuleMLSNoReadUp     = "MLS_NO_READ_UP"
	RuleLevelFloor      = "LEVEL_FLOOR"
	RuleFourEyes        = "FOUR_EYES"
)

// Decision is the outcome of one operation.
type Decision struct {
	Allowed bool
	Rule    string
	Reason  string // Thai, shown to the player
}

func allow(reason string) Decision { return Decision{true, RuleAllow, reason} }

func deny(rule, reason string) Decision { return Decision{false, rule, reason} }

func invalid() Decision {
	return deny(RuleInvalidInput, "ข้อมูลคำขอไม่ถูกต้อง (บทบาท สิทธิ์ หรือเป้าหมายไม่ตรงชนิด)")
}

// activeCheck guards every operation that acts as the active role.
func (s *State) activeCheck() (Decision, bool) {
	if !Assigned(s.Active) {
		return deny(RuleRoleNotAssigned, "บทบาทที่ใช้งานอยู่ไม่ได้รับมอบหมายให้คุณ"), false
	}
	return Decision{}, true
}

// Activate makes role the single active role.
func (s *State) Activate(role Role) Decision {
	if !role.Valid() {
		return invalid()
	}
	if !Assigned(role) {
		return deny(RuleRoleNotAssigned, "คุณไม่ได้รับมอบหมายบทบาท "+role.String())
	}
	s.Active = role
	return allow("เปลี่ยนบทบาทเป็น " + role.String() + " แล้ว")
}

// Read checks the access matrix first and then MLS no-read-up.
// It never changes the state.
func (s *State) Read(file Object) Decision {
	if !file.IsFile() {
		return invalid()
	}
	if d, ok := s.activeCheck(); !ok {
		return d
	}
	if !s.Rights.Has(Cell{s.Active, Read, file}) {
		return deny(RuleMatrixNoRight, "บทบาท "+s.Active.String()+" ไม่มีสิทธิ์ r บน "+file.String())
	}
	fs, _ := s.File(file)
	if PlayerClearance < fs.Level {
		return deny(RuleMLSNoReadUp, "แฟ้ม "+file.String()+" อยู่ระดับ "+fs.Level.String()+
			" สูงกว่าระดับความไว้วางใจของคุณ ("+PlayerClearance.String()+") ห้ามอ่านขึ้น")
	}
	return allow("เปิดอ่าน " + file.String() + " ได้")
}

// Take copies (right, object) from the row of role "from" to the active role.
func (s *State) Take(from Role, right Right, object Object) Decision {
	wanted := Cell{from, right, object}
	if !wanted.Valid() {
		return invalid()
	}
	if d, ok := s.activeCheck(); !ok {
		return d
	}
	if !s.Rights.Has(Cell{s.Active, Take, ObjectOf(from)}) {
		return deny(RuleMatrixNoRight, "บทบาท "+s.Active.String()+" ไม่มีสิทธิ์ t บน "+from.String())
	}
	if !s.Rights.Has(wanted) {
		return deny(RuleSourceNoRight, from.String()+" ไม่ได้ถือสิทธิ์ "+right.String()+" บน "+object.String())
	}
	s.Rights.Add(Cell{s.Active, right, object})
	return allow(s.Active.String() + " หยิบสิทธิ์ " + right.String() + " บน " + object.String() + " จาก " + from.String() + " แล้ว")
}

// Grant copies (right, object) from the active role to the row of role "to".
func (s *State) Grant(to Role, right Right, object Object) Decision {
	given := Cell{to, right, object}
	if !given.Valid() {
		return invalid()
	}
	if d, ok := s.activeCheck(); !ok {
		return d
	}
	if !s.Rights.Has(Cell{s.Active, Grant, ObjectOf(to)}) {
		return deny(RuleMatrixNoRight, "บทบาท "+s.Active.String()+" ไม่มีสิทธิ์ g บน "+to.String())
	}
	if !s.Rights.Has(Cell{s.Active, right, object}) {
		return deny(RuleSourceNoRight, "บทบาท "+s.Active.String()+" ไม่ได้ถือสิทธิ์ "+right.String()+" บน "+object.String()+" จึงมอบต่อไม่ได้")
	}
	s.Rights.Add(given)
	return allow(s.Active.String() + " มอบสิทธิ์ " + right.String() + " บน " + object.String() + " ให้ " + to.String() + " แล้ว")
}

// Declassify lowers a file by one level, subject to the four-eyes rule.
func (s *State) Declassify(file Object) Decision {
	if !file.IsFile() {
		return invalid()
	}
	if d, ok := s.activeCheck(); !ok {
		return d
	}
	if !s.Rights.Has(Cell{s.Active, Declassify, file}) {
		return deny(RuleMatrixNoRight, "บทบาท "+s.Active.String()+" ไม่มีสิทธิ์ d บน "+file.String())
	}
	fs, _ := s.File(file)
	if fs.Level == Public {
		return deny(RuleLevelFloor, "แฟ้ม "+file.String()+" อยู่ระดับต่ำสุดแล้ว")
	}
	sameSigner := fs.LastDeclassify == s.Active
	if s.FourEyesPerson {
		sameSigner = fs.LastDeclassify != RoleNone
	}
	if sameSigner {
		return deny(RuleFourEyes, "กฎสองลายเซ็น: ผู้ลดระดับแฟ้ม "+file.String()+" ครั้งล่าสุดจะลดระดับซ้ำเองไม่ได้")
	}
	s.SetFile(file, FileState{Level: fs.Level - 1, LastDeclassify: s.Active})
	return allow("ลดระดับ " + file.String() + " เหลือ " + (fs.Level - 1).String())
}

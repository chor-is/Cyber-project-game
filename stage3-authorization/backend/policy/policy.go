// Package policy is the pure authorization model of CTF stage 3:
// a Take-Grant access matrix, role activation and MLS levels.
//
// It has no database or HTTP code. The game (package authz) and the analyzer
// both drive the very same operations, so what the analyzer proves is what the
// player can do.
//
// The enforcement code is meant to be correct. The leak is in the policy data
// (InitialState) and in the four-eyes rule comparing role names instead of
// persons (State.FourEyesPerson == false).
package policy

// Level is a security level. A higher number is more secret.
type Level uint8

const (
	Public Level = iota
	Internal
	Secret
	TopSecret
)

// PlayerClearance is fixed for every player.
const PlayerClearance = Internal

// String returns the English label of the level.
func (l Level) String() string {
	switch l {
	case Public:
		return "PUBLIC"
	case Internal:
		return "INTERNAL"
	case Secret:
		return "SECRET"
	case TopSecret:
		return "TOP SECRET"
	}
	return "UNKNOWN"
}

// Role identifies a role. The zero value is not a role.
type Role uint8

const (
	RoleNone Role = iota
	Visitor
	Courier
	Auditor
	Keeper
)

const roleCount = 4

var roleNames = [...]string{"", "visitor", "courier", "auditor", "keeper"}

// Roles lists every role.
func Roles() []Role { return []Role{Visitor, Courier, Auditor, Keeper} }

// AssignedRoles lists the roles the player may activate.
func AssignedRoles() []Role { return []Role{Visitor, Courier} }

// Assigned reports whether the player may activate r.
func Assigned(r Role) bool { return r == Visitor || r == Courier }

// Valid reports whether r names a role.
func (r Role) Valid() bool { return r >= Visitor && r <= Keeper }

func (r Role) String() string {
	if !r.Valid() {
		return ""
	}
	return roleNames[r]
}

// ParseRole returns RoleNone for anything unknown.
func ParseRole(s string) Role {
	for _, r := range Roles() {
		if roleNames[r] == s {
			return r
		}
	}
	return RoleNone
}

// Right is one of r (read), d (declassify), t (take), g (grant).
type Right uint8

const (
	RightNone Right = iota
	Read
	Declassify
	Take
	Grant
)

var rightNames = [...]string{"", "r", "d", "t", "g"}

// Rights lists every right.
func Rights() []Right { return []Right{Read, Declassify, Take, Grant} }

func (r Right) String() string {
	if r > Grant {
		return ""
	}
	return rightNames[r]
}

// ParseRight returns RightNone for anything unknown.
func ParseRight(s string) Right {
	for _, r := range Rights() {
		if rightNames[r] == s {
			return r
		}
	}
	return RightNone
}

// Object is the target of a right: a file or a role. The zero value is nothing.
type Object uint8

const (
	ObjectNone Object = iota
	F1
	F2
	F3
	F4 // the flag
	F5 // decoy
	ObjVisitor
	ObjCourier
	ObjAuditor
	ObjKeeper
)

const fileCount = 5

var objectNames = [...]string{"", "F1", "F2", "F3", "F4", "F5", "visitor", "courier", "auditor", "keeper"}

// Files lists every file.
func Files() []Object { return []Object{F1, F2, F3, F4, F5} }

// Objects lists every file and role object.
func Objects() []Object {
	return []Object{F1, F2, F3, F4, F5, ObjVisitor, ObjCourier, ObjAuditor, ObjKeeper}
}

// ObjectOf returns the role as an object.
func ObjectOf(r Role) Object {
	if !r.Valid() {
		return ObjectNone
	}
	return ObjVisitor + Object(r-Visitor)
}

// IsFile reports whether o is a file.
func (o Object) IsFile() bool { return o >= F1 && o <= F5 }

// IsRole reports whether o is a role.
func (o Object) IsRole() bool { return o >= ObjVisitor && o <= ObjKeeper }

func (o Object) String() string {
	if o > ObjKeeper {
		return ""
	}
	return objectNames[o]
}

// ParseObject returns ObjectNone for anything unknown.
func ParseObject(s string) Object {
	for _, o := range Objects() {
		if objectNames[o] == s {
			return o
		}
	}
	return ObjectNone
}

// Cell is one right of one role on one object.
type Cell struct {
	Role   Role
	Right  Right
	Object Object
}

func (c Cell) String() string {
	return c.Role.String() + ": " + c.Right.String() + " " + c.Object.String()
}

// Every role has 18 type-valid cells: {r,d} x 5 files and {t,g} x 4 roles.
const (
	cellsPerRole = 2*fileCount + 2*roleCount
	cellCount    = roleCount * cellsPerRole
)

// index maps a type-valid cell to its bit. ok is false for any other cell.
func (c Cell) index() (int, bool) {
	if !c.Role.Valid() {
		return 0, false
	}
	base := int(c.Role-Visitor) * cellsPerRole
	switch {
	case (c.Right == Read || c.Right == Declassify) && c.Object.IsFile():
		return base + int(c.Right-Read)*fileCount + int(c.Object-F1), true
	case (c.Right == Take || c.Right == Grant) && c.Object.IsRole():
		return base + 2*fileCount + int(c.Right-Take)*roleCount + int(c.Object-ObjVisitor), true
	}
	return 0, false
}

// Valid reports whether the right fits the type of the object.
func (c Cell) Valid() bool {
	_, ok := c.index()
	return ok
}

// Matrix is the access matrix as a bit set. It can only hold type-valid cells.
type Matrix [2]uint64

// Has reports whether the cell is in the matrix.
func (m Matrix) Has(c Cell) bool {
	i, ok := c.index()
	return ok && m[i/64]&(1<<(i%64)) != 0
}

// Add puts a type-valid cell in the matrix and ignores any other cell.
func (m *Matrix) Add(c Cell) {
	if i, ok := c.index(); ok {
		m[i/64] |= 1 << (i % 64)
	}
}

// Remove takes a cell out of the matrix.
func (m *Matrix) Remove(c Cell) {
	if i, ok := c.index(); ok {
		m[i/64] &^= 1 << (i % 64)
	}
}

// Cells lists the content in a stable order (role, then right, then object).
func (m Matrix) Cells() []Cell {
	var out []Cell
	for _, role := range Roles() {
		for _, right := range Rights() {
			for _, obj := range Objects() {
				c := Cell{role, right, obj}
				if m.Has(c) {
					out = append(out, c)
				}
			}
		}
	}
	return out
}

// FileState is the mutable part of a file.
type FileState struct {
	Level          Level
	LastDeclassify Role // RoleNone when never declassified
}

// State is everything that can change for one player. It is a comparable value:
// copying it clones it and it can be used as a map key.
type State struct {
	Active Role
	Rights Matrix
	files  [fileCount]FileState
	// FourEyesPerson switches the four-eyes rule to "one person, one
	// signature". The game never sets it; the analyzer uses it to test a patch.
	// There is one player, so any second declassification of a file is denied.
	FourEyesPerson bool
}

// File returns the state of a file. ok is false if f is not a file.
func (s State) File(f Object) (FileState, bool) {
	if !f.IsFile() {
		return FileState{}, false
	}
	return s.files[f-F1], true
}

// SetFile overwrites the state of a file (used to load from storage).
func (s *State) SetFile(f Object, fs FileState) {
	if f.IsFile() {
		s.files[f-F1] = fs
	}
}

// InitialRights is the leaky policy table.
func InitialRights() []Cell {
	var out []Cell
	add := func(role Role, right Right, objs ...Object) {
		for _, o := range objs {
			out = append(out, Cell{role, right, o})
		}
	}
	add(Visitor, Read, F1, F2)

	add(Courier, Read, F1, F2, F5)
	add(Courier, Take, ObjAuditor)
	add(Courier, Grant, ObjVisitor)

	add(Auditor, Read, F1, F2, F3)
	add(Auditor, Declassify, F3, F4)
	add(Auditor, Take, ObjKeeper)

	add(Keeper, Read, F1, F2, F3, F4, F5)
	return out
}

// InitialLevel is the level a file starts at.
func InitialLevel(f Object) Level {
	switch f {
	case F1:
		return Public
	case F2:
		return Internal
	case F3:
		return Secret
	}
	return TopSecret // F4, F5 and, by default deny, anything unknown
}

// InitialState is the state every player starts from.
func InitialState() State {
	s := State{Active: Visitor}
	for _, c := range InitialRights() {
		s.Rights.Add(c)
	}
	for _, f := range Files() {
		s.SetFile(f, FileState{Level: InitialLevel(f)})
	}
	return s
}

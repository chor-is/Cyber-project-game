package authz

import "time"

type gameRow struct {
	PlayerID    string     `gorm:"primaryKey;size:128"`
	ActiveRole  string     `gorm:"size:16;not null"`
	FlagReadAt  *time.Time // set when this player was allowed to read F4; kept by reset
	CompletedAt *time.Time // set once by the first correct flag; kept by reset
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (gameRow) TableName() string { return "stage3_games" }

// rightRow is one cell of the player's own copy of the access matrix.
type rightRow struct {
	ID        uint64 `gorm:"primaryKey"`
	PlayerID  string `gorm:"size:128;not null;uniqueIndex:stage3_rights_cell,priority:1"`
	Role      string `gorm:"size:16;not null;uniqueIndex:stage3_rights_cell,priority:2"`
	RightName string `gorm:"size:1;not null;uniqueIndex:stage3_rights_cell,priority:3"`
	Object    string `gorm:"size:16;not null;uniqueIndex:stage3_rights_cell,priority:4"`
}

func (rightRow) TableName() string { return "stage3_rights" }

type fileStateRow struct {
	PlayerID       string `gorm:"primaryKey;size:128"`
	FileID         string `gorm:"primaryKey;size:4"`
	Level          int    `gorm:"not null"`
	LastDeclassify string `gorm:"size:16;not null"`
}

func (fileStateRow) TableName() string { return "stage3_file_states" }

// auditRow is append only: nothing in this package updates or deletes it.
type auditRow struct {
	ID        uint64    `gorm:"primaryKey" json:"id"`
	PlayerID  string    `gorm:"size:128;not null;index" json:"-"`
	Action    string    `gorm:"size:16;not null" json:"action"`
	Detail    string    `gorm:"size:100;not null" json:"detail"`
	Role      string    `gorm:"size:16;not null" json:"role"` // active role when attempted
	Allowed   bool      `gorm:"not null" json:"allowed"`
	Rule      string    `gorm:"size:32;not null" json:"rule"`
	CreatedAt time.Time `json:"at"`
}

func (auditRow) TableName() string { return "stage3_audit_logs" }

package authz

import (
	"context"
	"fmt"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"cpectf/stage3/policy"
)

type service struct {
	db *gorm.DB
}

// game is one player's game, loaded under a row lock inside a transaction.
type game struct {
	row   gameRow
	state policy.State
}

// ensure creates the game if it does not exist. Simultaneous first requests are
// safe: the primary key lets exactly one insert win, the others wait for it to
// commit and then do nothing.
func ensure(tx *gorm.DB, playerID string) error {
	res := tx.Clauses(clause.OnConflict{DoNothing: true}).
		Create(&gameRow{PlayerID: playerID, ActiveRole: policy.InitialState().Active.String()})
	if res.Error != nil || res.RowsAffected == 0 {
		return res.Error
	}
	return seed(tx, playerID)
}

// seed writes the initial matrix and file levels for a player.
func seed(tx *gorm.DB, playerID string) error {
	var rights []rightRow
	for _, c := range policy.InitialRights() {
		rights = append(rights, newRightRow(playerID, c))
	}
	if err := tx.Create(&rights).Error; err != nil {
		return err
	}
	var files []fileStateRow
	for _, f := range policy.Files() {
		files = append(files, fileStateRow{PlayerID: playerID, FileID: f.String(), Level: int(policy.InitialLevel(f))})
	}
	return tx.Create(&files).Error
}

func newRightRow(playerID string, c policy.Cell) rightRow {
	return rightRow{PlayerID: playerID, Role: c.Role.String(), RightName: c.Right.String(), Object: c.Object.String()}
}

// load rebuilds the policy state from the database only.
func load(tx *gorm.DB, playerID string) (*game, error) {
	g := &game{}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("player_id = ?", playerID).Take(&g.row).Error; err != nil {
		return nil, fmt.Errorf("lock game: %w", err)
	}
	g.state.Active = policy.ParseRole(g.row.ActiveRole)

	var rights []rightRow
	if err := tx.Where("player_id = ?", playerID).Find(&rights).Error; err != nil {
		return nil, err
	}
	for _, r := range rights {
		g.state.Rights.Add(policy.Cell{
			Role:   policy.ParseRole(r.Role),
			Right:  policy.ParseRight(r.RightName),
			Object: policy.ParseObject(r.Object),
		})
	}

	var files []fileStateRow
	if err := tx.Where("player_id = ?", playerID).Find(&files).Error; err != nil {
		return nil, err
	}
	// Default deny: a missing file row counts as the initial (high) level.
	for _, f := range policy.Files() {
		g.state.SetFile(f, policy.FileState{Level: policy.InitialLevel(f)})
	}
	for _, f := range files {
		g.state.SetFile(policy.ParseObject(f.FileID), policy.FileState{
			Level:          policy.Level(f.Level),
			LastDeclassify: policy.ParseRole(f.LastDeclassify),
		})
	}
	return g, nil
}

// withGame runs fn in one transaction holding the player's game row lock.
func (s *service) withGame(ctx context.Context, playerID string, fn func(tx *gorm.DB, g *game) error) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := ensure(tx, playerID); err != nil {
			return err
		}
		g, err := load(tx, playerID)
		if err != nil {
			return err
		}
		return fn(tx, g)
	})
}

// audit appends one attempt. It runs in the same transaction as its effect.
func audit(tx *gorm.DB, g *game, action, detail string, d policy.Decision) error {
	return tx.Create(&auditRow{
		PlayerID: g.row.PlayerID,
		Action:   action,
		Detail:   truncate(detail, 100),
		Role:     g.row.ActiveRole,
		Allowed:  d.Allowed,
		Rule:     d.Rule,
	}).Error
}

// truncate also drops bytes PostgreSQL would reject in a text column.
func truncate(s string, max int) string {
	out := make([]rune, 0, max)
	for _, r := range s {
		if r == 0 || r == utf8.RuneError {
			continue
		}
		if len(out) == max {
			break
		}
		out = append(out, r)
	}
	return string(out)
}

// apply decides one mutating move from the stored state, saves its effect and
// audits it, all in one transaction.
func (s *service) apply(ctx context.Context, playerID, action, detail string, move policy.Move) (policy.Decision, error) {
	var decision policy.Decision
	err := s.withGame(ctx, playerID, func(tx *gorm.DB, g *game) error {
		next := g.state
		decision = move.Apply(&next)
		if err := audit(tx, g, action, detail, decision); err != nil {
			return err
		}
		if !decision.Allowed {
			return nil // commit the audit entry of the denial
		}
		return save(tx, g, next)
	})
	return decision, err
}

// save writes the difference between the loaded state and next.
func save(tx *gorm.DB, g *game, next policy.State) error {
	id := g.row.PlayerID
	if next.Active != g.state.Active {
		if err := tx.Model(&g.row).Update("active_role", next.Active.String()).Error; err != nil {
			return err
		}
	}
	for _, c := range next.Rights.Cells() {
		if g.state.Rights.Has(c) {
			continue
		}
		row := newRightRow(id, c)
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return err
		}
	}
	for _, f := range policy.Files() {
		before, _ := g.state.File(f)
		after, _ := next.File(f)
		if before == after {
			continue
		}
		if err := tx.Model(&fileStateRow{}).Where("player_id = ? AND file_id = ?", id, f.String()).
			Updates(map[string]any{"level": int(after.Level), "last_declassify": after.LastDeclassify.String()}).Error; err != nil {
			return err
		}
	}
	return nil
}

// read decides a read. An allowed read of F4 is remembered in the game row.
func (s *service) read(ctx context.Context, playerID, detail string, file policy.Object) (d policy.Decision, level policy.Level, err error) {
	err = s.withGame(ctx, playerID, func(tx *gorm.DB, g *game) error {
		next := g.state
		d = next.Read(file)
		if fs, ok := g.state.File(file); ok {
			level = fs.Level
		}
		if err := audit(tx, g, "read", detail, d); err != nil {
			return err
		}
		if d.Allowed && file == policy.F4 && g.row.FlagReadAt == nil {
			return tx.Model(&g.row).Update("flag_read_at", time.Now()).Error
		}
		return nil
	})
	return d, level, err
}

// reset restores the start state. Audit log, flag_read_at and completed_at stay.
func (s *service) reset(ctx context.Context, playerID string) error {
	return s.withGame(ctx, playerID, func(tx *gorm.DB, g *game) error {
		if err := audit(tx, g, "reset", "", policy.Decision{Allowed: true, Rule: policy.RuleAllow}); err != nil {
			return err
		}
		if err := tx.Where("player_id = ?", playerID).Delete(&rightRow{}).Error; err != nil {
			return err
		}
		if err := tx.Where("player_id = ?", playerID).Delete(&fileStateRow{}).Error; err != nil {
			return err
		}
		if err := tx.Model(&g.row).Update("active_role", policy.InitialState().Active.String()).Error; err != nil {
			return err
		}
		return seed(tx, playerID)
	})
}

// submit checks a flag. The player must have been allowed to read F4 before.
// onComplete runs only for the first correct submission; if it fails, the
// completion is rolled back so the player can submit again.
func (s *service) submit(ctx context.Context, playerID string, matches bool, onComplete func(context.Context, string) error) (policy.Decision, error) {
	var d policy.Decision
	err := s.withGame(ctx, playerID, func(tx *gorm.DB, g *game) error {
		switch {
		case g.row.FlagReadAt == nil:
			d = policy.Decision{Rule: ruleFlagNotRead, Reason: "ยังไม่เคยเปิดอ่าน final-vault.txt ได้สำเร็จ จึงยังส่งธงไม่ได้"}
		case !matches:
			d = policy.Decision{Rule: ruleFlagWrong, Reason: "ธงไม่ถูกต้อง"}
		default:
			d = policy.Decision{Allowed: true, Rule: policy.RuleAllow, Reason: "ธงถูกต้อง ผ่านด่านแล้ว"}
		}
		if err := audit(tx, g, "flag", "", d); err != nil {
			return err
		}
		if !d.Allowed || g.row.CompletedAt != nil {
			return nil
		}
		if err := tx.Model(&g.row).Update("completed_at", time.Now()).Error; err != nil {
			return err
		}
		if onComplete != nil {
			if err := onComplete(ctx, playerID); err != nil {
				return fmt.Errorf("OnComplete: %w", err)
			}
		}
		return nil
	})
	return d, err
}

// logs returns the player's last 50 attempts, newest first.
func (s *service) logs(ctx context.Context, playerID string) ([]auditRow, error) {
	rows := []auditRow{}
	err := s.db.WithContext(ctx).Where("player_id = ?", playerID).Order("id DESC").Limit(50).Find(&rows).Error
	return rows, err
}

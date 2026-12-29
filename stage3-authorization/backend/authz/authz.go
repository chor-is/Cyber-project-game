// Package authz is the mountable HTTP module of CTF stage 3 (Authorization).
// The shared site calls Register once with its own database and identity.
package authz

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// MinSecretLen is the smallest accepted FlagSecret.
const MinSecretLen = 32

// Player is who the shared site says is calling.
type Player struct {
	ID           string // stable and unique, at most 128 bytes
	Stage2Passed bool
}

// Deps is what the shared site must provide.
type Deps struct {
	DB         *gorm.DB // PostgreSQL
	FlagSecret []byte   // at least MinSecretLen bytes, never stored or logged
	FlagPrefix string
	// Identify authenticates the request. An error or an empty ID means 401.
	Identify func(*gin.Context) (Player, error)
	// OnComplete is optional and called on the first correct flag of a player.
	// It runs inside the transaction: if it fails, the submission is rolled back.
	OnComplete func(ctx context.Context, playerID string) error
}

// Register migrates the stage3_ tables and mounts the routes under rg.
// It fails closed: nothing is mounted if a required dependency is missing.
func Register(rg *gin.RouterGroup, deps Deps) error {
	switch {
	case rg == nil:
		return errors.New("stage3: router group is nil")
	case deps.DB == nil:
		return errors.New("stage3: Deps.DB is required")
	case deps.Identify == nil:
		return errors.New("stage3: Deps.Identify is required")
	case len(deps.FlagSecret) < MinSecretLen:
		return fmt.Errorf("stage3: Deps.FlagSecret must be at least %d bytes", MinSecretLen)
	case deps.FlagPrefix == "":
		return errors.New("stage3: Deps.FlagPrefix is required")
	}
	if err := deps.DB.AutoMigrate(&gameRow{}, &rightRow{}, &fileStateRow{}, &auditRow{}); err != nil {
		return fmt.Errorf("stage3: migrate: %w", err)
	}
	deps.FlagSecret = append([]byte(nil), deps.FlagSecret...)
	h := &handlers{svc: &service{db: deps.DB}, deps: deps}
	h.routes(rg)
	return nil
}

// flagFor derives the flag of one player. It is never stored.
func flagFor(secret []byte, prefix, playerID string) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("stage3|" + playerID))
	return prefix + "{" + hex.EncodeToString(mac.Sum(nil)[:16]) + "}"
}

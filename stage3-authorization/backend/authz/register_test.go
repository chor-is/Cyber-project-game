package authz

import (
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// These tests need no database.

func TestRegisterFailsClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	identify := func(*gin.Context) (Player, error) { return Player{}, nil }
	good := Deps{DB: &gorm.DB{}, FlagSecret: make([]byte, 32), FlagPrefix: "X", Identify: identify}
	cases := map[string]func(*Deps){
		"no DB":        func(d *Deps) { d.DB = nil },
		"no Identify":  func(d *Deps) { d.Identify = nil },
		"no secret":    func(d *Deps) { d.FlagSecret = nil },
		"short secret": func(d *Deps) { d.FlagSecret = make([]byte, 31) },
		"no prefix":    func(d *Deps) { d.FlagPrefix = "" },
	}
	for name, breakIt := range cases {
		deps := good
		breakIt(&deps)
		r := gin.New()
		if err := Register(r.Group("/s3"), deps); err == nil {
			t.Errorf("%s: Register accepted it", name)
		}
		if n := len(r.Routes()); n != 0 {
			t.Errorf("%s: %d routes mounted", name, n)
		}
	}
}

func TestFlagIsPerPlayerAndSecret(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	a := flagFor(secret, "CPECTF", "alice")
	if a != flagFor(secret, "CPECTF", "alice") {
		t.Error("not stable")
	}
	if a == flagFor(secret, "CPECTF", "bob") {
		t.Error("same flag for two players")
	}
	if a == flagFor([]byte("another-secret-another-secret-xx"), "CPECTF", "alice") {
		t.Error("secret not used")
	}
	if len(a) != len("CPECTF{}")+32 {
		t.Errorf("unexpected length: %d", len(a))
	}
}

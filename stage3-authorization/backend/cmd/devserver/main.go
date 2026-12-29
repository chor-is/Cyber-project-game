// Command devserver runs stage 3 alone, for development and demos only.
// It has no login: anyone gets a fresh anonymous player that has already
// "passed stage 2". Never expose it to real competitors.
package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"cpectf/stage3/authz"
)

const cookieName = "stage3_dev_player"

func main() {
	if os.Getenv("STAGE3_DEV") != "1" {
		log.Fatal("devserver has NO authentication; set STAGE3_DEV=1 to run it for development or a demo")
	}
	log.Println("WARNING: stage 3 DEV SERVER. No login, Stage2Passed is always true. Do not use in the real competition.")

	secret := []byte(os.Getenv("FLAG_SECRET"))
	if len(secret) < authz.MinSecretLen {
		log.Fatalf("FLAG_SECRET must be at least %d bytes (see: go run ./cmd/gensecret)", authz.MinSecretLen)
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL is required")
	}
	prefix := os.Getenv("FLAG_PREFIX")
	if prefix == "" {
		prefix = "CPECTF"
	}
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8083"
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Warn)})
	if err != nil {
		log.Fatalf("database: %v", err)
	}

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())
	if err := r.SetTrustedProxies(nil); err != nil {
		log.Fatal(err)
	}

	cookieKey := sign(secret, "stage3-dev-cookie")
	err = authz.Register(r.Group("/api/stage3"), authz.Deps{
		DB:         db,
		FlagSecret: secret,
		FlagPrefix: prefix,
		Identify:   identify(cookieKey),
	})
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("listening on %s", addr)
	server := &http.Server{Addr: addr, Handler: r, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second}
	log.Fatal(server.ListenAndServe())
}

func sign(key []byte, msg string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(msg))
	return m.Sum(nil)
}

// identify reads the signed player cookie, or issues a new random player.
func identify(key []byte) func(*gin.Context) (authz.Player, error) {
	return func(c *gin.Context) (authz.Player, error) {
		if v, err := c.Cookie(cookieName); err == nil {
			id, mac, ok := strings.Cut(v, ".")
			if ok && hmac.Equal([]byte(mac), []byte(hex.EncodeToString(sign(key, id)))) {
				return authz.Player{ID: id, Stage2Passed: true}, nil
			}
		}
		raw := make([]byte, 16)
		if _, err := rand.Read(raw); err != nil {
			return authz.Player{}, err
		}
		id := "dev-" + hex.EncodeToString(raw)
		c.SetSameSite(http.SameSiteLaxMode)
		c.SetCookie(cookieName, id+"."+hex.EncodeToString(sign(key, id)), 7*24*3600, "/", "", false, true)
		return authz.Player{ID: id, Stage2Passed: true}, nil
	}
}

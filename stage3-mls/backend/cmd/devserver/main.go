// devserver ใช้ลองด่าน 3 บนเครื่องตัวเองเท่านั้น ห้ามนำขึ้น server จริง
// ตัวตนมาจาก header ที่ใครก็ปลอมได้ จึงต้องตั้ง STAGE3_DEV=1 ถึงจะยอมรัน
package main

import (
	"log"
	"os"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"cpectf/stage3mls/stage3"
)

func main() {
	if os.Getenv("STAGE3_DEV") != "1" {
		log.Fatal("devserver has no real login; set STAGE3_DEV=1 to run it on your own machine")
	}
	db, err := gorm.Open(postgres.Open(os.Getenv("DATABASE_URL")), &gorm.Config{})
	if err != nil {
		log.Fatal(err)
	}
	r := gin.Default()
	err = stage3.Register(r.Group("/api/stage3"), stage3.Deps{
		DB:         db,
		FlagSecret: []byte(os.Getenv("FLAG_SECRET")),
		FlagPrefix: os.Getenv("FLAG_PREFIX"),
		// ตัวตนปลอมสำหรับ dev เท่านั้น
		Identify: func(c *gin.Context) (string, bool) {
			return c.GetHeader("X-Dev-Player"), c.GetHeader("X-Dev-Stage2") == "1"
		},
		OnComplete: func(player string) { log.Printf("stage3 completed: %q", player) },
	})
	if err != nil {
		log.Fatal(err)
	}
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8084"
	}
	log.Fatal(r.Run(addr))
}

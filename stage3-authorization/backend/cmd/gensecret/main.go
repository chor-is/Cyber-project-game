// Command gensecret prints fresh random values for the .env file.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
)

func main() {
	for _, name := range []string{"POSTGRES_PASSWORD", "FLAG_SECRET"} {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s=%s\n", name, hex.EncodeToString(b))
	}
}

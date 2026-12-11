package main

import (
	"log"
	"net/http"
	"os"
	"shiftly"
)

func main() {
	secret := os.Getenv("JWT_SECRET")
	if len(secret) < 32 {
		log.Fatal("JWT_SECRET must be set to at least 32 characters")
	}
	db, err := shiftly.Open(os.Getenv("DATABASE_PATH"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	log.Println("Shiftly API listening on :8090")
	log.Fatal(http.ListenAndServe(":8090", shiftly.New(db, []byte(secret))))
}

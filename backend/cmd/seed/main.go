package main

import (
	"log"
	"os"
	"shiftly"
)

func main() {
	db, err := shiftly.Open(os.Getenv("DATABASE_PATH"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := shiftly.Seed(db); err != nil {
		log.Fatal(err)
	}
	log.Println("Demo users and shifts seeded")
}

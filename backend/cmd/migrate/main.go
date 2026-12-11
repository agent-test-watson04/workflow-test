package main

import (
	"log"
	"os"
	"shiftly"
	"shiftly/migrations"
)

func main() {
	db, err := shiftly.Connect(os.Getenv("DATABASE_PATH"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := migrations.Apply(db); err != nil {
		log.Fatal(err)
	}
	log.Println("Migrations applied")
}

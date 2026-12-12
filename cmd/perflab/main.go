package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"os"

	"github.com/yumestk/shionari/internal/perflab"
)

func main() {
	dir := flag.String("dir", "", "new directory inside the isolated performance lab")
	tier := flag.String("tier", "small", "small, medium, large or stress")
	mode := flag.String("mode", "db", "db, mixed, images, anomalies, images-jpeg, images-png or images-hd")
	flag.Parse()
	if *dir == "" {
		log.Fatal("-dir is required")
	}
	fixture, err := perflab.Generate(context.Background(), *dir, *tier, *mode)
	if err != nil {
		log.Fatal(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(fixture); err != nil {
		log.Fatal(err)
	}
}

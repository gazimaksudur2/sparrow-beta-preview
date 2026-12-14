package main

import (
	"log"
	"os"
	"strconv"

	"github.com/beego/beego/v2/server/web"

	"sparrowPresto/controllers"
	"sparrowPresto/internal/categorydb"
	"sparrowPresto/routers"
	"sparrowPresto/services"
)

func main() {
	app, err := services.Init()
	if err != nil {
		log.Fatalf("bootstrap services: %v", err)
	}
	log.Printf("CDN base URL: %s", app.BaseURL)

	if err := routers.Init(); err != nil {
		log.Fatalf("register routes: %v", err)
	}

	if app.PGDSN != "" {
		store, err := categorydb.Open(app.PGDSN)
		if err != nil {
			log.Fatalf("category database: %v", err)
		}
		defer store.Close()
		controllers.CategoryStore = store
	}

	web.BConfig.AppName = "sparrowPresto"
	web.BConfig.WebConfig.AutoRender = false
	web.BConfig.WebConfig.DirectoryIndex = false
	web.SetStaticPath("/static", "static")
	web.SetStaticPath("/images", "images")

	if port := os.Getenv("PORT"); port != "" {
		if p, err := strconv.Atoi(port); err == nil {
			web.BConfig.Listen.HTTPPort = p
		} else {
			log.Fatalf("invalid PORT %q: %v", port, err)
		}
	}

	web.Run()
}

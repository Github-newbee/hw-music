package main

import (
	"io/fs"
	"log"
	"os"

	"hw-music/internal/desktop"
	"hw-music/internal/webassets"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

// dev.cmd sets this to "development" when linking the local debug executable.
var mygoEnvironment = "production"

func main() {
	if err := os.Setenv("MYGO_ENV", mygoEnvironment); err != nil {
		log.Fatal(err)
	}
	files, err := fs.Sub(webassets.Files, "dist")
	if err != nil {
		log.Fatal(err)
	}
	mygo.Use(updater.Plugin)
	desktop.Run(files)
}

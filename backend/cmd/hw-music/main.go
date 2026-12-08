package main

// MyGo loads icon group 1 from the executable for its Windows window classes.
//go:generate go run github.com/akavel/rsrc@v0.10.2 -ico app.ico -arch amd64 -o icon_windows_amd64.syso
//go:generate go run github.com/akavel/rsrc@v0.10.2 -ico app.ico -arch arm64 -o icon_windows_arm64.syso
//go:generate go run github.com/akavel/rsrc@v0.10.2 -ico app.ico -arch 386 -o icon_windows_386.syso

import (
	"io/fs"
	"log"
	"os"

	"hw-music/internal/desktop"
	"hw-music/internal/webassets"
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
	desktop.Run(files)
}

package main

import (
	"embed"
	"log"

	"additiongame/internal/desktop"
	"additiongame/internal/protocol"
	"additiongame/internal/session"
	"additiongame/internal/storage"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	application.RegisterEvent[session.SessionUpdate]("game:update")
	application.RegisterEvent[protocol.LobbyView]("lobby:update")
	application.RegisterEvent[session.ConnectionState]("connection:update")
}

func main() {
	var store *storage.Store
	if dbPath, err := storage.DefaultDBPath(); err == nil {
		if st, err := storage.Open(dbPath); err == nil {
			store = st
			defer store.Close()
		}
	}

	gameService := desktop.NewGameService(nil)
	gameService.SetStore(store)
	replayService := desktop.NewReplayService(store)

	app := application.New(application.Options{
		Name:        "AdditionGame",
		Description: "加法游戏（Addition Game）桌面客户端",
		Services: []application.Service{
			application.NewService(gameService),
			application.NewService(replayService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	gameService.SetEmitter(func(eventName string, data any) {
		app.Event.Emit(eventName, data)
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "加法游戏 — Addition Game",
		Width:            1280,
		Height:           800,
		MinWidth:         1024,
		MinHeight:        640,
		BackgroundColour: application.NewRGB(17, 24, 39),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

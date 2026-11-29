package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/jiayx/ielts-native/internal/app"
	"github.com/jiayx/ielts-native/internal/pack"
	"github.com/jiayx/ielts-native/internal/state"
)

func main() {
	mgr, err := pack.NewManager("")
	if err != nil {
		log.Fatalf("init pack manager: %v", err)
	}
	st, err := state.Load("")
	if err != nil {
		log.Fatalf("load app state: %v", err)
	}

	application := app.New(mgr, st)

	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:         "IELTS Native",
			TitleBarStyle: mygo.TitleBarHiddenInset,
			Width:         1320,
			Height:        860,
			MinWidth:      980,
			MinHeight:     660,
			Content:       ui.View(application.View),
		})
		application.Window = w

		// Drag & drop any .zip / .ielts pack onto the window to install immediately
		w.OnFileDrop(func(e *mygo.FileDropEvent) {
			for _, p := range e.Paths {
				w.Update(func() {
					application.ImportLocalZip(p)
				})
			}
		})

		w.OnClose(func(_ *mygo.CloseEvent) {
			application.Audio.Close()
			_ = application.State.Save()
		})

		// Auto-refresh subscribed catalogs on startup
		application.RefreshCatalogs()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

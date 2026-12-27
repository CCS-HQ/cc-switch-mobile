package main

import (
	"log"
	"os"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"ccswitch-mobile/internal/app"
	"ccswitch-mobile/internal/app/fake"
	"ccswitch-mobile/internal/i18n"
	"ccswitch-mobile/internal/view"
)

const phoneBackground = "light-dark(#F6F5F2, #101114)"

func main() {
	mygo.App.SetName("CC Switch Mobile")
	mygo.App.SetLanguages("zh-Hans", "en")

	var api app.API
	if os.Getenv("CCSWITCH_FAKE") == "1" {
		api = fake.New()
	} else {
		api = app.NewService(app.Options{
			SecretGet: func(key string) (string, error) {
				value, err := mygo.Secrets.Get(key)
				return string(value), err
			},
			SecretSet: func(key, value string) error {
				return mygo.Secrets.Set(key, []byte(value))
			},
			SecretDelete: mygo.Secrets.Delete,
		})
	}
	defer api.Close()

	lang := api.Settings().Language
	if lang == "" {
		lang = i18n.FromSystem(mygo.App.PreferredLanguages())
	}
	i18n.SetLang(lang)

	shell := view.New(api)
	defer shell.Close()

	switch api.Settings().Appearance {
	case "dark":
		shell.SetForceDark(true)
	case "light":
		shell.SetForceDark(false)
	}

	mygo.App.OnOpenURL(shell.OpenPairingLink)
	mygo.Power.OnSuspend(func() { api.SetBackground(true) })
	mygo.Power.OnResume(func() {
		api.SetBackground(false)
		api.Resumed()
	})
	mygo.Network.OnChanged(func(mygo.NetworkStatus) {
		api.NetworkChanged()
	})

	mygo.App.WhenReady(func() {
		opts := mygo.WindowOptions{
			Title:           "CC Switch Mobile",
			Content:         ui.View(shell.View),
			BackgroundColor: phoneBackground,
		}
		// Keep a pure-phone portrait window during desktop debugging.
		if runtime.GOOS != "android" && runtime.GOOS != "ios" {
			opts.Width = 396
			opts.Height = 852
			opts.MinWidth = 360
			opts.MinHeight = 640
		}
		win := mygo.NewWindow(opts)
		shell.Attach(win)
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

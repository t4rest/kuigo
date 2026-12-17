package main

import (
	"context"
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/t4rest/kuigo/internal/app"
	"github.com/t4rest/kuigo/internal/config"
	"github.com/t4rest/kuigo/internal/infrastructure/database"
	"github.com/t4rest/kuigo/internal/infrastructure/kubectl"
	"github.com/t4rest/kuigo/internal/infrastructure/logging"
	"github.com/t4rest/kuigo/internal/modules/changes"
	"github.com/t4rest/kuigo/internal/modules/commands"
	"github.com/t4rest/kuigo/internal/modules/kubernetes"
	"github.com/t4rest/kuigo/internal/modules/launcher"
	"github.com/t4rest/kuigo/internal/modules/settings"
	"github.com/t4rest/kuigo/internal/modules/terminal"
)

//go:embed all:frontend/dist
var assets embed.FS

const launchEvent = "launch:ready"
const resultEvent = "command:result"

func main() {
	if err := run(); err != nil {
		slog.Error("startup failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger, closeLog, err := logging.Setup(cfg.LogDir)
	if err != nil {
		return err
	}
	db, err := database.Open(context.Background(), cfg.DBPath)
	if err != nil {
		logger.Error("database startup failed", "error", err)
		closeLog()
		desktop := application.New(application.Options{Name: config.AppName})
		desktop.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
			desktop.Dialog.Error().SetTitle("Could not start KuiGo").SetMessage("Could not initialize settings. " + err.Error()).Show()
			desktop.Quit()
		})
		return desktop.Run()
	}
	prefs := settings.NewService(db)
	application.RegisterEvent[commands.Result](resultEvent)
	application.RegisterEvent[bool](launchEvent)
	launches := &launcher.Queue{}
	cwd, _ := os.Getwd()
	launches.Add(os.Args, cwd)
	client := func(ctx context.Context) (*kubectl.Client, error) {
		current, err := prefs.Get(ctx)
		if err != nil {
			return nil, errors.New("could not read kubectl preferences")
		}
		return kubectl.New(current.KubectlPath)
	}
	reviews := changes.New(func(ctx context.Context) (changes.Client, error) { return client(ctx) })
	terminals := terminal.New(func(ctx context.Context, ref kubernetes.Ref, container string) (*exec.Cmd, error) {
		c, err := client(ctx)
		if err != nil {
			return nil, err
		}
		return c.PodShell(ctx, ref, container)
	})
	service := commands.New(func(ctx context.Context) (kubernetes.Reader, error) { return client(ctx) }, func(result commands.Result) {
		application.Get().Event.Emit(resultEvent, result)
	})

	// macOS can exit without returning from Run. Both paths share cleanup.
	cleanup := sync.OnceFunc(func() {
		reviews.Close()
		terminals.Close()
		service.Close()
		if err := db.Close(); err != nil {
			logger.Error("close database", "error", err)
		}
		logger.Info("shutdown complete")
		closeLog()
	})
	defer cleanup()

	desktop := application.New(application.Options{
		Name:        config.AppName,
		Description: "A graphical Kubernetes terminal",
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: fmt.Sprintf("com.t4rest.kuigo.%x", sha256.Sum256([]byte(cfg.DataDir))),
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				desktop := application.Get()
				if launches.Add(data.Args, data.WorkingDir) {
					desktop.Event.Emit(launchEvent, true)
				}
				if win, ok := desktop.Window.GetByName("main"); ok {
					win.Show()
					win.Focus()
				}
			},
		},
		Mac: application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Services: []application.Service{
			application.NewService(app.NewSettingsService(prefs)),
			application.NewService(&app.ChangeService{Changes: reviews}),
			application.NewService(&app.LaunchService{Queue: launches}),
			application.NewService(app.NewCommandService(service)),
			application.NewService(app.NewTerminalService(terminals)),
			application.NewService(app.NewResourceService(service)),
		},
		Assets:     application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		OnShutdown: cleanup,
	})
	logger.Info("started", "version", config.Version)
	desktop.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "main", Title: config.AppName, Width: 1160, Height: 780, MinWidth: 760, MinHeight: 520,
		Mac:              application.MacWindow{InvisibleTitleBarHeight: 48, TitleBar: application.MacTitleBarHiddenInset},
		BackgroundColour: application.NewRGB(16, 19, 26),
		URL:              "/",
	})
	return desktop.Run()
}

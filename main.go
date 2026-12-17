package main

import (
	"context"
	"embed"
	"errors"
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
	"github.com/t4rest/kuigo/internal/modules/commands"
	"github.com/t4rest/kuigo/internal/modules/kubernetes"
	"github.com/t4rest/kuigo/internal/modules/settings"
	"github.com/t4rest/kuigo/internal/modules/terminal"
)

//go:embed all:frontend/dist
var assets embed.FS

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
	logger.Info("started", "version", config.Version)
	prefs := settings.NewService(db)
	application.RegisterEvent[commands.Result](resultEvent)
	client := func(ctx context.Context) (*kubectl.Client, error) {
		current, err := prefs.Get(ctx)
		if err != nil {
			return nil, errors.New("could not read kubectl preferences")
		}
		return kubectl.New(current.KubectlPath)
	}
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
		Mac:         application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Services: []application.Service{
			application.NewService(app.NewSettingsService(prefs)),
			application.NewService(app.NewCommandService(service)),
			application.NewService(app.NewTerminalService(terminals)),
			application.NewService(app.NewResourceService(service)),
		},
		Assets:     application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		OnShutdown: cleanup,
	})
	desktop.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: config.AppName, Width: 1160, Height: 780, MinWidth: 760, MinHeight: 520,
		Mac:              application.MacWindow{InvisibleTitleBarHeight: 48, TitleBar: application.MacTitleBarHiddenInset},
		BackgroundColour: application.NewRGB(16, 19, 26),
		URL:              "/",
	})
	return desktop.Run()
}

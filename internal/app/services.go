// Package app exposes the desktop API. Domain code has no Wails dependency.
package app

import (
	"context"
	"time"

	"github.com/t4rest/kuigo/internal/modules/changes"
	"github.com/t4rest/kuigo/internal/modules/commands"
	"github.com/t4rest/kuigo/internal/modules/kubernetes"
	"github.com/t4rest/kuigo/internal/modules/launcher"
	"github.com/t4rest/kuigo/internal/modules/settings"
	"github.com/t4rest/kuigo/internal/modules/terminal"
)

type CommandService struct{ service *commands.Service }

func NewCommandService(s *commands.Service) *CommandService { return &CommandService{service: s} }
func (s *CommandService) Start(paneID, runID, input string, scope kubernetes.Scope) error {
	return s.service.Start(paneID, runID, input, scope)
}
func (s *CommandService) Cancel(paneID, runID string) { s.service.Cancel(paneID, runID) }

type ResourceService struct{ service *commands.Service }

func NewResourceService(s *commands.Service) *ResourceService { return &ResourceService{service: s} }
func (s *ResourceService) Inspect(ctx context.Context, ref kubernetes.Ref) (kubernetes.Details, error) {
	return s.service.Inspect(ctx, ref)
}

func (s *ResourceService) Choices(ctx context.Context, scope kubernetes.Scope, field string) ([]string, error) {
	return s.service.Choices(ctx, scope, field)
}

func (s *ResourceService) ListEvents(ctx context.Context, ref kubernetes.Ref) ([]kubernetes.Event, error) {
	return s.service.ListEvents(ctx, ref)
}

func (s *ResourceService) StartLogs(paneID, runID string, ref kubernetes.Ref, opts kubernetes.LogOptions) error {
	return s.service.StartLogs(paneID, runID, ref, opts)
}

// Expose session operations only. Application shutdown owns Manager.Close.
type TerminalService struct{ manager *terminal.Manager }

func NewTerminalService(m *terminal.Manager) *TerminalService { return &TerminalService{manager: m} }
func (s *TerminalService) Open(ctx context.Context, req terminal.Request) error {
	return s.manager.Open(ctx, req)
}
func (s *TerminalService) Read(id string) (terminal.Frame, error) { return s.manager.Read(id) }
func (s *TerminalService) Write(id, data string) error            { return s.manager.Write(id, data) }
func (s *TerminalService) Resize(id string, cols, rows uint16) error {
	return s.manager.Resize(id, cols, rows)
}
func (s *TerminalService) Stop(id string) { s.manager.Stop(id) }

type LaunchService struct{ Queue *launcher.Queue }

func (s *LaunchService) Take() []launcher.Request { return s.Queue.Take() }

type ChangeService struct{ Changes *changes.Service }

func (s *ChangeService) Preview(ctx context.Context, req changes.Request) (changes.Preview, error) {
	return s.Changes.Preview(ctx, req)
}
func (s *ChangeService) Confirm(ctx context.Context, token string) error {
	return s.Changes.Confirm(ctx, token)
}
func (s *ChangeService) Cancel(token string) { s.Changes.Cancel(token) }

type SettingsService struct{ service *settings.Service }

func NewSettingsService(s *settings.Service) *SettingsService { return &SettingsService{service: s} }
func (s *SettingsService) Get(ctx context.Context) (settings.Settings, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return s.service.Get(ctx)
}
func (s *SettingsService) Update(ctx context.Context, in settings.Settings) (settings.Settings, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return s.service.Update(ctx, in)
}

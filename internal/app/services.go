// Package app exposes the desktop API. Domain code has no Wails dependency.
package app

import (
	"context"
	"time"

	"github.com/t4rest/kuigo/internal/modules/commands"
	"github.com/t4rest/kuigo/internal/modules/kubernetes"
	"github.com/t4rest/kuigo/internal/modules/settings"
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

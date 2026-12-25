package status_page

// Incidents (PP-420): notices that members post on a status page for its visitors. A page shows the
// ones that aren't resolved.

import (
	"context"
	"errors"
	"strings"
	"time"

	"peekaping/internal/modules/workspace"
	"peekaping/internal/validation"
)

// ErrIncidentNotFound is an incident that the page doesn't have
var ErrIncidentNotFound = errors.New("incident not found")

// Incident is a notice on a status page
type Incident struct {
	ID       string `json:"id"`
	Title    string `json:"title" example:"Payments are delayed"`
	Message  string `json:"message" doc:"Plain text, which may have line breaks" example:"We are working with our provider on a fix."`
	Severity string `json:"severity" enum:"info,warning,critical" example:"warning"`
	// ResolvedAt is nil while the incident is open
	ResolvedAt *time.Time `json:"resolved_at" nullable:"true" doc:"When the incident was resolved, null while it is open"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// PublicIncidentDTO is an open incident as a visitor reads it
type PublicIncidentDTO struct {
	ID        string    `json:"id"`
	Title     string    `json:"title" example:"Payments are delayed"`
	Message   string    `json:"message" doc:"Plain text, which may have line breaks"`
	Severity  string    `json:"severity" enum:"info,warning,critical" example:"warning"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CreateIncidentDTO is a new incident
type CreateIncidentDTO struct {
	Title    string `json:"title" validate:"required,max=150" doc:"1 to 150 characters, not blank" example:"Payments are delayed"`
	Message  string `json:"message,omitempty" validate:"max=5000" doc:"Plain text of at most 5000 characters, which may have line breaks"`
	Severity string `json:"severity,omitempty" validate:"oneof=info warning critical" enum:"info,warning,critical" default:"info"`
}

// UpdateIncidentDTO changes the fields it gives
type UpdateIncidentDTO struct {
	Title    *string `json:"title,omitempty" validate:"omitempty,min=1,max=150" doc:"1 to 150 characters, not blank"`
	Message  *string `json:"message,omitempty" validate:"omitempty,max=5000" doc:"Plain text of at most 5000 characters, which may have line breaks"`
	Severity *string `json:"severity,omitempty" validate:"omitempty,oneof=info warning critical" enum:"info,warning,critical"`
	Resolved *bool   `json:"resolved,omitempty" doc:"True resolves the incident, which takes it off the public page, and false opens it again. Resolving a resolved incident keeps the time it was resolved."`
}

// InvalidIncidentError is an incident that no page can have
type InvalidIncidentError struct{ Reason string }

func (e *InvalidIncidentError) Error() string { return e.Reason }

// IncidentRepository stores the incidents of a page the caller has loaded already
type IncidentRepository interface {
	// List is the page's incidents: the open ones first, and each group newest first
	List(ctx context.Context, statusPageID string) ([]*Incident, error)
	// ListOpen is the page's open incidents, newest first
	ListOpen(ctx context.Context, statusPageID string) ([]*Incident, error)
	// Find is an incident of the page, or ErrIncidentNotFound
	Find(ctx context.Context, statusPageID, id string) (*Incident, error)
	Create(ctx context.Context, statusPageID string, incident *Incident) error
	// Update writes the incident's fields, or answers ErrIncidentNotFound
	Update(ctx context.Context, statusPageID string, incident *Incident) error
	// Delete removes an incident of the page, or answers ErrIncidentNotFound
	Delete(ctx context.Context, statusPageID, id string) error
}

// IncidentService works on the incidents of a workspace's status pages. A page of another workspace
// is ErrNotFound.
type IncidentService interface {
	List(ctx context.Context, workspaceID workspace.ID, statusPageID string) ([]*Incident, error)
	// ListPublic is the open incidents of a published page the caller has loaded already
	ListPublic(ctx context.Context, statusPageID string) ([]*PublicIncidentDTO, error)
	Create(ctx context.Context, workspaceID workspace.ID, statusPageID string, dto *CreateIncidentDTO) (*Incident, error)
	Update(ctx context.Context, workspaceID workspace.ID, statusPageID, id string, dto *UpdateIncidentDTO) (*Incident, error)
	Delete(ctx context.Context, workspaceID workspace.ID, statusPageID, id string) error
}

type incidentService struct {
	pages     Repository
	incidents IncidentRepository
}

func NewIncidentService(pages Repository, incidents IncidentRepository) IncidentService {
	return &incidentService{pages: pages, incidents: incidents}
}

// requirePage is ErrNotFound unless the page is in the workspace
func (s *incidentService) requirePage(ctx context.Context, workspaceID workspace.ID, id string) error {
	page, err := s.pages.FindByID(ctx, workspaceID, id)
	if err != nil {
		return err
	}
	if page == nil {
		return ErrNotFound
	}
	return nil
}

func (s *incidentService) List(ctx context.Context, workspaceID workspace.ID, statusPageID string) ([]*Incident, error) {
	if err := s.requirePage(ctx, workspaceID, statusPageID); err != nil {
		return nil, err
	}
	return s.incidents.List(ctx, statusPageID)
}

func (s *incidentService) ListPublic(ctx context.Context, statusPageID string) ([]*PublicIncidentDTO, error) {
	open, err := s.incidents.ListOpen(ctx, statusPageID)
	if err != nil {
		return nil, err
	}
	public := make([]*PublicIncidentDTO, len(open))
	for i, incident := range open {
		public[i] = &PublicIncidentDTO{
			ID: incident.ID, Title: incident.Title, Message: incident.Message, Severity: incident.Severity,
			CreatedAt: incident.CreatedAt, UpdatedAt: incident.UpdatedAt,
		}
	}
	return public, nil
}

func (s *incidentService) Create(ctx context.Context, workspaceID workspace.ID, statusPageID string, dto *CreateIncidentDTO) (*Incident, error) {
	if err := s.requirePage(ctx, workspaceID, statusPageID); err != nil {
		return nil, err
	}
	dto.Title = strings.TrimSpace(dto.Title)
	if dto.Severity == "" {
		dto.Severity = "info"
	}
	if err := validation.Validate.Struct(dto); err != nil {
		return nil, &InvalidIncidentError{Reason: err.Error()}
	}
	now := time.Now().UTC()
	incident := &Incident{Title: dto.Title, Message: dto.Message, Severity: dto.Severity, CreatedAt: now, UpdatedAt: now}
	if err := s.incidents.Create(ctx, statusPageID, incident); err != nil {
		return nil, err
	}
	return incident, nil
}

func (s *incidentService) Update(ctx context.Context, workspaceID workspace.ID, statusPageID, id string, dto *UpdateIncidentDTO) (*Incident, error) {
	if err := s.requirePage(ctx, workspaceID, statusPageID); err != nil {
		return nil, err
	}
	incident, err := s.incidents.Find(ctx, statusPageID, id)
	if err != nil {
		return nil, err
	}
	if dto.Title != nil {
		trimmed := strings.TrimSpace(*dto.Title)
		dto.Title = &trimmed
	}
	if err := validation.Validate.Struct(dto); err != nil {
		return nil, &InvalidIncidentError{Reason: err.Error()}
	}
	incident.change(dto, time.Now().UTC())
	if err := s.incidents.Update(ctx, statusPageID, incident); err != nil {
		return nil, err
	}
	return incident, nil
}

// change gives the incident the fields that the update has
func (i *Incident) change(dto *UpdateIncidentDTO, now time.Time) {
	for _, field := range []struct{ to, from *string }{{&i.Title, dto.Title}, {&i.Message, dto.Message}, {&i.Severity, dto.Severity}} {
		if field.from != nil {
			*field.to = *field.from
		}
	}
	if dto.Resolved != nil {
		if !*dto.Resolved {
			i.ResolvedAt = nil
		} else if i.ResolvedAt == nil {
			i.ResolvedAt = &now
		}
	}
	i.UpdatedAt = now
}

func (s *incidentService) Delete(ctx context.Context, workspaceID workspace.ID, statusPageID, id string) error {
	if err := s.requirePage(ctx, workspaceID, statusPageID); err != nil {
		return err
	}
	return s.incidents.Delete(ctx, statusPageID, id)
}

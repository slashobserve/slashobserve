package revisions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/httpapi"
)

const MaxContextRefs = 20

const (
	ContextDashboard   = "dashboard"
	ContextPanel       = "panel"
	ContextObservation = "observation"
	ContextSavedSearch = "saved_search"
	ContextDatasource  = "datasource"
	ContextService     = "service"
	ContextTimeRange   = "time_range"
	ContextPerson      = "person"
	ContextAgent       = "agent"
)

type ContextRef struct {
	Kind     string `json:"kind"`
	ID       string `json:"id,omitempty"`
	ParentID string `json:"parent_id,omitempty"`
	Name     string `json:"name,omitempty"`
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
}

type contextKey struct{}

type subjectKey struct{}

type ContextSubject struct {
	Kind string
	ID   pgtype.UUID
}

type Mentionables interface {
	Person(ctx context.Context, by auth.Principal, user pgtype.UUID, on ContextSubject) (name string, ok bool, err error)
	Agent(ctx context.Context, by auth.Principal, id string) (name string, ok bool, err error)
}

func WithMentionables(m Mentionables) Option {
	return func(s *Service) { s.mentionables = m }
}

func WithContextSubject(ctx context.Context, kind string, id pgtype.UUID) context.Context {
	return context.WithValue(ctx, subjectKey{}, ContextSubject{Kind: kind, ID: id})
}

func contextSubject(ctx context.Context) (ContextSubject, bool) {
	on, ok := ctx.Value(subjectKey{}).(ContextSubject)
	return on, ok && on.ID.Valid
}

func WithContext(ctx context.Context, refs []ContextRef) context.Context {
	return context.WithValue(ctx, contextKey{}, refs)
}

func contextFrom(ctx context.Context) []ContextRef {
	refs, _ := ctx.Value(contextKey{}).([]ContextRef)
	return refs
}

func contextColumn(ctx context.Context) []byte {
	return encodeContext(contextFrom(ctx))
}

func encodeContext(refs []ContextRef) []byte {
	if len(refs) == 0 {
		return nil
	}
	raw, err := json.Marshal(refs)
	if err != nil {
		return nil
	}
	return raw
}

func decodeContext(raw []byte) []ContextRef {
	var refs []ContextRef
	if len(raw) == 0 || json.Unmarshal(raw, &refs) != nil {
		return nil
	}
	return refs
}

func ContextOf(raw []byte) []ContextRef {
	return decodeContext(raw)
}

func (s *Service) WithRequestedContext(ctx context.Context, by auth.Principal, refs []ContextRef) (context.Context, error) {
	checked, err := s.CheckContext(ctx, by, refs)
	if err != nil || len(checked) == 0 {
		return ctx, err
	}
	return WithContext(ctx, checked), nil
}

func (s *Service) CheckContext(ctx context.Context, by auth.Principal, refs []ContextRef) ([]ContextRef, error) {
	if len(refs) > MaxContextRefs {
		return nil, refused("context takes at most %d references", MaxContextRefs)
	}
	checked := make([]ContextRef, 0, len(refs))
	for _, ref := range refs {
		named, err := s.checkRef(ctx, by, ref)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(checked, named) {
			checked = append(checked, named)
		}
	}
	if n := countKind(checked, ContextTimeRange); n > 1 {
		return nil, refused("context takes one time_range")
	}
	return checked, nil
}

func countKind(refs []ContextRef, kind string) int {
	n := 0
	for _, ref := range refs {
		if ref.Kind == kind {
			n++
		}
	}
	return n
}

func unreadable(ref ContextRef) error {
	return refused("context: the %s %q is not something you can read", strings.ReplaceAll(ref.Kind, "_", " "), ref.ID)
}

func (s *Service) checkRef(ctx context.Context, by auth.Principal, ref ContextRef) (ContextRef, error) {
	switch ref.Kind {
	case ContextDashboard:
		return s.checkDashboardRef(ctx, by, ref)
	case ContextPanel:
		return s.checkPanelRef(ctx, by, ref)
	case ContextObservation:
		return s.checkObservationRef(ctx, by, ref)
	case ContextSavedSearch:
		return s.checkSavedSearchRef(ctx, by, ref)
	case ContextDatasource:
		return s.checkDatasourceRef(ctx, by, ref)
	case ContextService:
		return s.checkServiceRef(ctx, by, ref)
	case ContextTimeRange:
		return checkTimeRangeRef(ref)
	case ContextPerson:
		return s.checkPersonRef(ctx, by, ref)
	case ContextAgent:
		return s.checkAgentRef(ctx, by, ref)
	}
	return ContextRef{}, refused("context: kind must be dashboard, panel, observation, saved_search, datasource, service, time_range, person or agent")
}

func contextUUID(ref ContextRef, id string) (pgtype.UUID, error) {
	parsed, err := db.ParseUUID(id)
	if err != nil {
		return pgtype.UUID{}, refused("context: %s id must be a UUID", strings.ReplaceAll(ref.Kind, "_", " "))
	}
	return parsed, nil
}

func (s *Service) dashboardTitle(ctx context.Context, by auth.Principal, ref ContextRef, id pgtype.UUID) (string, error) {
	if _, err := s.dashboardAccess(ctx, id, by); err != nil {
		if errors.Is(err, ErrDashboardNotFound) || errors.Is(err, ErrForbidden) {
			return "", unreadable(ref)
		}
		return "", err
	}
	row, err := s.db.Queries().GetDashboard(ctx, id)
	if err != nil {
		return "", fmt.Errorf("read the dashboard of a context reference: %w", err)
	}
	return row.Dashboard.Title, nil
}

func (s *Service) checkDashboardRef(ctx context.Context, by auth.Principal, ref ContextRef) (ContextRef, error) {
	id, err := contextUUID(ref, ref.ID)
	if err != nil {
		return ContextRef{}, err
	}
	title, err := s.dashboardTitle(ctx, by, ref, id)
	if err != nil {
		return ContextRef{}, err
	}
	return ContextRef{Kind: ref.Kind, ID: id.String(), Name: title}, nil
}

func (s *Service) checkPanelRef(ctx context.Context, by auth.Principal, ref ContextRef) (ContextRef, error) {
	if ref.ID == "" || len(ref.ID) > 64 || ref.ParentID == "" {
		return ContextRef{}, refused("context: a panel needs its id and its dashboard as parent_id")
	}
	dashboard, err := contextUUID(ref, ref.ParentID)
	if err != nil {
		return ContextRef{}, err
	}
	if _, err := s.dashboardTitle(ctx, by, ref, dashboard); err != nil {
		return ContextRef{}, err
	}
	latest, _, err := s.baseVersionFor(ctx, dashboard, nil)
	if err != nil {
		return ContextRef{}, err
	}
	dash, err := s.specs.VersionSpec(ctx, dashboard, latest)
	if err != nil {
		return ContextRef{}, fmt.Errorf("read the dashboard of a context reference: %w", err)
	}
	entry, ok := dash.FindPanel(ref.ID)
	if !ok {
		return ContextRef{}, refused("context: the dashboard has no panel %q", ref.ID)
	}
	name := entry.Panel.Title
	if name == "" {
		name = ref.ID
	}
	return ContextRef{Kind: ref.Kind, ID: ref.ID, ParentID: dashboard.String(), Name: name}, nil
}

func (s *Service) checkObservationRef(ctx context.Context, by auth.Principal, ref ContextRef) (ContextRef, error) {
	id, err := contextUUID(ref, ref.ID)
	if err != nil {
		return ContextRef{}, err
	}
	if _, _, err := s.observationAccess(ctx, id, by); err != nil {
		if errors.Is(err, ErrObservationNotFound) || errors.Is(err, ErrForbidden) {
			return ContextRef{}, unreadable(ref)
		}
		return ContextRef{}, err
	}
	row, err := s.db.Queries().ObservationByID(ctx, id)
	if err != nil {
		return ContextRef{}, fmt.Errorf("read the observation of a context reference: %w", err)
	}
	return ContextRef{Kind: ref.Kind, ID: id.String(), Name: row.Title}, nil
}

func (s *Service) checkSavedSearchRef(ctx context.Context, by auth.Principal, ref ContextRef) (ContextRef, error) {
	id, err := contextUUID(ref, ref.ID)
	if err != nil {
		return ContextRef{}, err
	}
	row, err := s.db.Queries().GetSavedSearch(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ContextRef{}, unreadable(ref)
	}
	if err != nil {
		return ContextRef{}, fmt.Errorf("read the saved search of a context reference: %w", err)
	}
	if _, abilities, err := s.access.Folder(ctx, by, row.FolderID); err != nil || !abilities.View {
		if err == nil || errors.Is(err, folders.ErrNotFound) || errors.Is(err, folders.ErrNoAccess) || errors.Is(err, folders.ErrForbidden) {
			return ContextRef{}, unreadable(ref)
		}
		return ContextRef{}, err
	}
	return ContextRef{Kind: ref.Kind, ID: id.String(), Name: row.Title}, nil
}

func (s *Service) checkDatasourceRef(ctx context.Context, by auth.Principal, ref ContextRef) (ContextRef, error) {
	uids, err := s.checkDatasources(ctx, by, []string{ref.ID})
	if err != nil {
		return ContextRef{}, unreadable(ref)
	}
	return ContextRef{Kind: ref.Kind, ID: uids[0], Name: uids[0]}, nil
}

func (s *Service) checkServiceRef(ctx context.Context, by auth.Principal, ref ContextRef) (ContextRef, error) {
	names, err := checkNames("context service", []string{ref.ID}, 1)
	if err != nil {
		return ContextRef{}, err
	}
	out := ContextRef{Kind: ref.Kind, ID: names[0], Name: names[0]}
	if ref.ParentID != "" {
		parent, err := s.checkDatasources(ctx, by, []string{ref.ParentID})
		if err != nil {
			return ContextRef{}, unreadable(ContextRef{Kind: ContextDatasource, ID: ref.ParentID})
		}
		out.ParentID = parent[0]
	}
	return out, nil
}

func (s *Service) checkPersonRef(ctx context.Context, by auth.Principal, ref ContextRef) (ContextRef, error) {
	id, err := contextUUID(ref, ref.ID)
	if err != nil {
		return ContextRef{}, err
	}
	on, ok := contextSubject(ctx)
	if !ok || s.mentionables == nil {
		return ContextRef{}, unreadable(ref)
	}
	name, ok, err := s.mentionables.Person(ctx, by, id, on)
	if err != nil {
		return ContextRef{}, fmt.Errorf("read the person of a context reference: %w", err)
	}
	if !ok {
		return ContextRef{}, unreadable(ref)
	}
	return ContextRef{Kind: ref.Kind, ID: id.String(), Name: name}, nil
}

func (s *Service) checkAgentRef(ctx context.Context, by auth.Principal, ref ContextRef) (ContextRef, error) {
	if ref.ID == "" || len(ref.ID) > 64 {
		return ContextRef{}, refused("context: an agent needs its id")
	}
	if s.mentionables == nil {
		return ContextRef{}, unreadable(ref)
	}
	name, ok, err := s.mentionables.Agent(ctx, by, ref.ID)
	if err != nil {
		return ContextRef{}, fmt.Errorf("read the agent of a context reference: %w", err)
	}
	if !ok {
		return ContextRef{}, unreadable(ref)
	}
	return ContextRef{Kind: ref.Kind, ID: ref.ID, Name: name}, nil
}

func checkTimeRangeRef(ref ContextRef) (ContextRef, error) {
	from, to := strings.TrimSpace(ref.From), strings.TrimSpace(ref.To)
	if _, _, err := investigateWindow(&from, &to, time.Now(), false); err != nil {
		return ContextRef{}, refused("context time_range: %s", err.Error())
	}
	return ContextRef{Kind: ref.Kind, From: from, To: to}, nil
}

func contextDatasources(refs []ContextRef) []string {
	var uids []string
	for _, ref := range refs {
		if ref.Kind == ContextDatasource {
			uids = append(uids, ref.ID)
		}
	}
	return uids
}

func contextServices(refs []ContextRef) []string {
	var names []string
	for _, ref := range refs {
		if ref.Kind == ContextService {
			names = append(names, ref.ID)
		}
	}
	return names
}

func contextWindow(refs []ContextRef) (from, to *time.Time) {
	for _, ref := range refs {
		if ref.Kind != ContextTimeRange {
			continue
		}
		start, end, err := investigateWindow(&ref.From, &ref.To, time.Now(), false)
		if err != nil {
			return nil, nil
		}
		return start, end
	}
	return nil, nil
}

func unionNames(scoped, named []string) []string {
	out := slices.Clone(scoped)
	for _, name := range named {
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

type contextJSON struct {
	Kind     string  `json:"kind"`
	ID       *string `json:"id"`
	ParentID *string `json:"parent_id"`
	Name     string  `json:"name"`
	From     *string `json:"from"`
	To       *string `json:"to"`
}

func newContextJSON(refs []ContextRef) []contextJSON {
	out := make([]contextJSON, 0, len(refs))
	for _, ref := range refs {
		out = append(out, contextJSON{
			Kind: ref.Kind, ID: httpapi.OptionalString(ref.ID), ParentID: httpapi.OptionalString(ref.ParentID),
			Name: ref.Name, From: httpapi.OptionalString(ref.From), To: httpapi.OptionalString(ref.To),
		})
	}
	return out
}

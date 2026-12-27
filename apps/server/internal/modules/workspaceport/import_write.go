package workspaceport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"peekaping/internal/modules/monitor"
	"peekaping/internal/modules/monitor_group"
	"peekaping/internal/modules/notification_channel"
	"peekaping/internal/modules/proxy"
	"peekaping/internal/modules/shared"
	"peekaping/internal/modules/tag"
	"peekaping/internal/modules/workspace"
)

// writer makes the records of a plan inside one transaction. A record that links to others finds
// their IDs by the refs of the file, in the maps of the records made before it; a ref with no ID
// belongs to a record that was left out, and the link is dropped.
type writer struct {
	s      *ServiceImpl
	id     workspace.ID
	userID string
	plan   *importPlan
	seen   *string

	tagIDs, proxyIDs, channelIDs, groupIDs, monitorIDs map[string]string
	created                                            Created
	replaced                                           []Change
	monitors                                           []*monitor.Model
}

// write makes the plan's records in one transaction. It returns the monitors it made, to be
// published once the transaction has committed.
func (s *ServiceImpl) write(ctx context.Context, id workspace.ID, userID string, plan *importPlan, seen *string) (*ImportResult, []*monitor.Model, error) {
	w := &writer{
		s: s, id: id, userID: userID, plan: plan, seen: seen,
		tagIDs: plan.reusedTags, proxyIDs: map[string]string{}, channelIDs: map[string]string{},
		groupIDs: map[string]string{}, monitorIDs: map[string]string{},
	}
	err := s.deps.Transactor.WithTx(ctx, func(ctx context.Context) error {
		steps := []func(context.Context) error{w.stillOwner, w.settings, w.tags, w.proxies, w.channels, w.groups, w.monitorRecords, w.maintenances, w.statusPages}
		for _, step := range steps {
			if err := step(ctx); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return &ImportResult{Created: w.created, Changes: append([]Change{}, plan.changes...), ReplacedSettings: w.replaced}, w.monitors, nil
}

// stillOwner refuses a caller who lost the role after the request began. It holds the owners' rows
// until the transaction ends, so that a removal is either seen here or waits for the import.
func (w *writer) stillOwner(ctx context.Context) error {
	owners, err := w.s.deps.Members.LockOwners(ctx, w.id)
	if err != nil {
		return fmt.Errorf("read the owners of the workspace: %w", err)
	}
	if !slices.Contains(owners, w.userID) {
		return workspace.ErrForbidden
	}
	return nil
}

// settings stores the plan's settings. What it replaces is what each write found, so that a change
// made meanwhile is either seen here or waits for the import. It refuses if the caller agreed to
// something else in the preview.
func (w *writer) settings(ctx context.Context) error {
	var retention, notify *shared.SettingModel
	var err error
	if days := w.plan.settings.retentionDays; days != 0 {
		model := &shared.SettingModel{Value: strconv.Itoa(days), Type: "int"}
		if retention, err = w.s.deps.Settings.ReplaceByKey(ctx, w.id, workspace.DataRetentionPeriodKey, model); err != nil {
			return fmt.Errorf("store the data retention period: %w", err)
		}
	}
	if days := w.plan.settings.certDays; days != nil {
		encoded, err := json.Marshal(days)
		if err != nil {
			return err
		}
		model := &shared.SettingModel{Value: string(encoded), Type: "json"}
		if notify, err = w.s.deps.Settings.ReplaceByKey(ctx, w.id, workspace.CertExpiryNotifyDaysKey, model); err != nil {
			return fmt.Errorf("store the certificate expiry days: %w", err)
		}
	}
	w.replaced = w.plan.settings.replaced(settingsOf(retention, notify))
	if w.seen != nil && *w.seen != summary(w.replaced) {
		return ErrSettingsChanged
	}
	return nil
}

func (w *writer) tags(ctx context.Context) error {
	for _, t := range w.plan.tags {
		made, err := w.s.deps.TagService.Create(ctx, w.id, &tag.CreateUpdateDto{Name: t.Name, Color: t.Color, Description: t.Description})
		if err != nil {
			return fmt.Errorf("create tag %s: %w", t.Ref, err)
		}
		w.tagIDs[t.Ref] = made.ID
		w.created.Tags++
	}
	return nil
}

func (w *writer) proxies(ctx context.Context) error {
	for _, p := range w.plan.proxies {
		dto := &proxy.CreateUpdateDto{Protocol: p.Protocol, Host: p.Host, Port: p.Port, Auth: p.Auth, Username: p.Username, Password: p.Password}
		made, err := w.s.deps.ProxyService.Create(ctx, w.id, dto)
		if err != nil {
			return fmt.Errorf("create proxy %s: %w", p.Ref, err)
		}
		w.proxyIDs[p.Ref] = made.ID
		w.created.Proxies++
	}
	return nil
}

func (w *writer) channels(ctx context.Context) error {
	for _, c := range w.plan.channels {
		config, err := configText(c.Config)
		if err != nil {
			return err
		}
		dto := &notification_channel.CreateUpdateDto{Name: c.Name, Type: c.Type, Active: c.Active, IsDefault: c.IsDefault, Events: c.Events, Config: config}
		made, err := w.s.deps.ChannelService.Create(ctx, w.id, dto)
		if err != nil {
			return fmt.Errorf("create notification channel %s: %w", c.Ref, err)
		}
		w.channelIDs[c.Ref] = made.ID
		w.created.NotificationChannels++
	}
	return nil
}

// groups makes the plan's groups, each after its parent. The file's check has seen to it that
// every parent is in the file, no group is inside itself, and each name is one the create route
// takes. So they are stored directly, with the workspace held once: the service reads every group of
// the workspace for each one it makes.
func (w *writer) groups(ctx context.Context) error {
	children := map[string][]MonitorGroup{}
	for _, g := range w.plan.groups {
		children[g.ParentRef] = append(children[g.ParentRef], g)
	}
	// The queue starts with the top level and grows by the children of each group made
	queue := children[""]
	if len(queue) == 0 {
		return nil
	}
	if err := w.s.deps.Groups.LockWorkspace(ctx, w.id); err != nil {
		return err
	}
	for i := 0; i < len(queue); i++ {
		if err := w.group(ctx, queue[i]); err != nil {
			return fmt.Errorf("create monitor group %s: %w", queue[i].Ref, err)
		}
		queue = append(queue, children[queue[i].Ref]...)
	}
	return nil
}

func (w *writer) group(ctx context.Context, g MonitorGroup) error {
	made, err := w.s.deps.Groups.Create(ctx, w.id, &monitor_group.Model{Name: g.Name, ParentID: w.groupIDs[g.ParentRef], Position: g.Position})
	if err != nil {
		return err
	}
	w.groupIDs[g.Ref] = made.ID
	w.created.MonitorGroups++
	return nil
}

// resolve turns the refs of a file into the IDs of the records made, leaving out those that were not
func resolve(refs []string, ids map[string]string) []string {
	resolved := make([]string, 0, len(refs))
	for _, ref := range refs {
		if id, ok := ids[ref]; ok {
			resolved = append(resolved, id)
		}
	}
	return resolved
}

func (w *writer) monitorRecords(ctx context.Context) error {
	for _, m := range w.plan.monitors {
		m.dto.NotificationIds = resolve(m.channelRefs, w.channelIDs)
		m.dto.TagIds = resolve(m.tagRefs, w.tagIDs)
		m.dto.ProxyId = w.proxyIDs[m.proxyRef]
		groupID := w.groupIDs[m.groupRef]
		m.dto.GroupID = &groupID
		made, err := w.s.deps.MonitorService.CreateWithoutEvent(ctx, w.id, m.dto)
		if err != nil {
			return refuseMonitor(m.ref, err)
		}
		if err := w.placeMonitor(ctx, made, m.position); err != nil {
			return fmt.Errorf("place monitor %s: %w", m.ref, err)
		}
		w.monitorIDs[m.ref] = made.ID
		w.monitors = append(w.monitors, made)
		w.created.Monitors++
	}
	return nil
}

// placeMonitor gives a monitor the position the file holds for it. A new monitor is one nobody
// placed already, so position 0 writes nothing.
func (w *writer) placeMonitor(ctx context.Context, made *monitor.Model, position int) error {
	if position == 0 {
		return nil
	}
	made.Position = position
	return w.s.deps.Monitors.Place(ctx, w.id, shared.Placed{ID: made.ID, Container: made.GroupID, Position: position})
}

// refuseMonitor turns a refusal of the monitor service that is about the monitor, and not about
// the install's state, into a problem with the file
func refuseMonitor(ref string, err error) error {
	var rule *monitor.InvalidLocationRuleError
	var probes *monitor.InvalidProbesError
	var token *monitor.PushTokenAlreadyUsedError
	if errors.As(err, &rule) || errors.As(err, &probes) || errors.As(err, &token) {
		return &InvalidFileError{Problems: []Problem{{Record: RecordMonitor, Ref: ref, Message: err.Error()}}}
	}
	return fmt.Errorf("create monitor %s: %w", ref, err)
}

func (w *writer) maintenances(ctx context.Context) error {
	for _, window := range w.plan.maintenances {
		monitorIDs := resolve(window.MonitorRefs, w.monitorIDs)
		if _, err := w.s.deps.MaintenanceService.Create(ctx, w.id, maintenanceModel(window), monitorIDs); err != nil {
			return fmt.Errorf("create maintenance window %s: %w", window.Ref, err)
		}
		w.created.Maintenances++
	}
	return nil
}

func (w *writer) statusPages(ctx context.Context) error {
	for _, p := range w.plan.pages {
		p.dto.MonitorIDs = resolve(p.monitorRefs, w.monitorIDs)
		p.dto.Sections = sectionDtos(p.sections, func(refs []string) []string { return resolve(refs, w.monitorIDs) })
		page, err := w.s.deps.StatusPageService.CreateWithLinks(ctx, w.id, p.dto)
		if err != nil {
			return fmt.Errorf("create status page %s: %w", p.ref, err)
		}
		for _, incident := range p.incidents {
			// Not through the service, which posts an open incident as of now
			if err := w.s.deps.Incidents.Create(ctx, page.ID, incident.record()); err != nil {
				return fmt.Errorf("create an incident of status page %s: %w", p.ref, err)
			}
			w.created.Incidents++
		}
		w.created.StatusPages++
	}
	return nil
}

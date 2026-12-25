package workspaceport

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"peekaping/internal/limits"
	"peekaping/internal/modules/workspace"
	"peekaping/internal/netguard"
)

// What an import does to a file that is fine in itself so that the workspace and the install take
// it: it reads the target and decides, and writes nothing. Each rule is one function, and each
// change it makes is an entry of the report, never an error.

// fitter fits the document to a workspace. The steps share what they have decided: the records
// left out, and the plan's limits.
type fitter struct {
	s      *ServiceImpl
	id     workspace.ID
	doc    *Document
	plan   *importPlan
	found  *problems
	limits limits.Limits
	// skippedProxies maps the ref of a proxy that is left out to its address
	skippedProxies map[string]string
}

func (s *ServiceImpl) fit(ctx context.Context, id workspace.ID, doc *Document, found *problems) (*importPlan, error) {
	f := &fitter{
		s: s, id: id, doc: doc, found: found,
		plan:           &importPlan{reusedTags: map[string]string{}, groups: doc.MonitorGroups, maintenances: doc.Maintenances},
		skippedProxies: map[string]string{},
	}
	var err error
	if f.limits, err = s.limitsOf(ctx, id); err != nil {
		return nil, err
	}
	steps := []func(context.Context) error{f.fitSettings, f.fitTags, f.fitProxies, f.fitChannels, f.fitMonitors, f.fitStatusPages}
	for _, step := range steps {
		if err := step(ctx); err != nil {
			return nil, err
		}
	}
	return f.plan, nil
}

// limitsOf are the workspace's limits, none when the install has no source of them
func (s *ServiceImpl) limitsOf(ctx context.Context, id workspace.ID) (limits.Limits, error) {
	if s.deps.Limits == nil {
		return limits.Limits{}, nil
	}
	l, _, err := s.deps.Limits.For(ctx, id)
	return l, err
}

// fitSettings keeps the data retention period within the plan's cap. The certificate expiry days
// and the workspace's name are not the plan's business: the days come as given, and the name stays.
func (f *fitter) fitSettings(ctx context.Context) error {
	f.plan.settings = settingsPlan{retentionDays: f.doc.Settings.DataRetentionDays, certDays: f.doc.Settings.CertExpiryNotifyDays}
	days, ceiling := f.plan.settings.retentionDays, f.limits.RetentionDays
	if ceiling != nil && days > *ceiling {
		f.plan.settings.retentionDays = *ceiling
		f.plan.add(Change{Kind: ChangeRetentionCapped, Record: RecordSettings, Name: "dataRetentionDays", From: strconv.Itoa(days), To: strconv.Itoa(*ceiling)})
	}
	return f.reportReplacedSettings(ctx)
}

// reportReplacedSettings names each setting of the workspace that gets another value: what it was is
// lost, and a shorter period deletes history
func (f *fitter) reportReplacedSettings(ctx context.Context) error {
	current, err := f.s.currentSettings(ctx, f.id)
	if err != nil {
		return err
	}
	planned := f.plan.settings
	if days := planned.retentionDays; days != 0 && days != current.DataRetentionDays {
		f.plan.replaced = append(f.plan.replaced, Change{Kind: ChangeRetentionReplaced, Record: RecordSettings, Name: "dataRetentionDays", From: strconv.Itoa(current.DataRetentionDays), To: strconv.Itoa(days)})
	}
	if days := planned.certDays; days != nil && !slices.Equal(days, current.CertExpiryNotifyDays) {
		f.plan.replaced = append(f.plan.replaced, Change{Kind: ChangeCertDaysReplaced, Record: RecordSettings, Name: "certExpiryNotifyDays", From: joinDays(current.CertExpiryNotifyDays), To: joinDays(days)})
	}
	return nil
}

// joinDays writes days as "7, 14, 21"
func joinDays(days []int) string { return strings.Join(each(days, strconv.Itoa), ", ") }

// fitTags reuses the tag of the workspace that has the same name. The comparison is the tag
// service's own, since tag names are unique within a workspace.
func (f *fitter) fitTags(ctx context.Context) error {
	for _, t := range f.doc.Tags {
		existing, err := f.s.deps.Tags.FindByName(ctx, f.id, t.Name)
		if err != nil {
			return err
		}
		if existing == nil {
			f.plan.tags = append(f.plan.tags, t)
			continue
		}
		f.plan.reusedTags[t.Ref] = existing.ID
		f.plan.add(Change{Kind: ChangeTagReused, Record: RecordTag, Ref: t.Ref, Name: t.Name, To: existing.ID})
	}
	return nil
}

// address tells a proxy by, since it has no name
func (p Proxy) address() string { return p.Protocol + "://" + p.Host + ":" + strconv.Itoa(p.Port) }

// fitProxies leaves out a proxy at an address the private target block refuses
func (f *fitter) fitProxies(context.Context) error {
	for _, p := range f.doc.Proxies {
		address := p.address()
		var blocked *netguard.TargetError
		if err := f.s.deps.Guard.CheckLiteral(p.Host); errors.As(err, &blocked) {
			f.skippedProxies[p.Ref] = address
			f.plan.add(Change{Kind: ChangeProxySkippedTargetNotAllowed, Record: RecordProxy, Ref: p.Ref, Name: address, Reason: blocked.Code})
			continue
		}
		f.plan.proxies = append(f.plan.proxies, p)
	}
	return nil
}

// fitChannels leaves out a channel the API would refuse in this workspace: one that sends to an
// address the private target block refuses, and an install email channel that the install or the
// workspace can't take. Saved secrets come as the file gives them.
func (f *fitter) fitChannels(ctx context.Context) error {
	for _, c := range f.doc.NotificationChannels {
		config, err := configText(c.Config)
		if err != nil || f.s.deps.Providers.ValidateConfig(c.Type, config) != nil {
			continue // the check reported it
		}
		reason, err := f.s.deps.Providers.Refusal(ctx, f.id, c.Type, config)
		if err != nil {
			return err
		}
		if reason != "" {
			f.plan.add(Change{Kind: ChangeChannelSkipped, Record: RecordNotificationChannel, Ref: c.Ref, Name: c.Name, Reason: reason, Monitors: f.usersOf(c.Ref)})
			continue
		}
		f.plan.channels = append(f.plan.channels, c)
	}
	return nil
}

// usersOf are the names of the file's monitors that notify the channel
func (f *fitter) usersOf(channelRef string) []string {
	var names []string
	for _, m := range f.doc.Monitors {
		if slices.Contains(m.NotificationChannelRefs, channelRef) {
			names = append(names, m.Name)
		}
	}
	return names
}

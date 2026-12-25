package workspaceport

import "context"

// ImportPreview is what an import would do: its answer, and the records it would make by name
type ImportPreview struct {
	ImportResult
	Records PlannedRecords
	// Replaces sums up ReplacedSettings. Import takes it back, to refuse if it isn't so any more.
	Replaces string
}

// PlannedRecords are the records an import would make, in the order of the file
type PlannedRecords struct {
	Tags                 []string          `json:"tags"`
	Proxies              []string          `json:"proxies" doc:"Each proxy's address"`
	NotificationChannels []PlannedChannel  `json:"notificationChannels"`
	MonitorGroups        []PlannedGroup    `json:"monitorGroups"`
	Monitors             []PlannedMonitor  `json:"monitors"`
	Maintenances         []string          `json:"maintenances"`
	StatusPages          []PlannedPage     `json:"statusPages"`
	Incidents            []PlannedIncident `json:"incidents"`
}

type PlannedChannel struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type PlannedGroup struct {
	Ref       string `json:"ref"`
	Name      string `json:"name"`
	ParentRef string `json:"parentRef,omitempty" doc:"The ref of the group it is in"`
}

type PlannedMonitor struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Active   bool   `json:"active" doc:"false for a monitor that comes in paused"`
	GroupRef string `json:"groupRef,omitempty" doc:"The ref of the group it is in"`
}

type PlannedPage struct {
	Title string `json:"title"`
	Slug  string `json:"slug"`
}

type PlannedIncident struct {
	Title string `json:"title"`
	Page  string `json:"page" doc:"The title of its status page"`
	// Public tells an owner what visitors will read as soon as the import is done
	Public bool `json:"public" doc:"Whether visitors see it right after the import: it is open and its status page is published"`
}

func (s *ServiceImpl) Preview(ctx context.Context, doc *Document) (*ImportPreview, error) {
	_, plan, err := s.plan(ctx, doc)
	if err != nil {
		return nil, err
	}
	return &ImportPreview{
		ImportResult: ImportResult{Created: plan.counts(), Changes: append([]Change{}, plan.changes...), ReplacedSettings: plan.replaced},
		Records:      plan.records(),
		Replaces:     summary(plan.replaced),
	}, nil
}

// counts are the records that writing the plan makes
func (p *importPlan) counts() Created {
	return Created{
		Tags: len(p.tags), Proxies: len(p.proxies), NotificationChannels: len(p.channels), MonitorGroups: len(p.groups),
		Monitors: len(p.monitors), Maintenances: len(p.maintenances), StatusPages: len(p.pages),
		Incidents: len(p.incidents()),
	}
}

func (p *importPlan) records() PlannedRecords {
	return PlannedRecords{
		Tags:    each(p.tags, func(t Tag) string { return t.Name }),
		Proxies: each(p.proxies, Proxy.address),
		NotificationChannels: each(p.channels, func(c NotificationChannel) PlannedChannel {
			return PlannedChannel{Name: c.Name, Type: c.Type}
		}),
		MonitorGroups: each(p.groups, func(g MonitorGroup) PlannedGroup {
			return PlannedGroup{Ref: g.Ref, Name: g.Name, ParentRef: g.ParentRef}
		}),
		Monitors: each(p.monitors, func(m plannedMonitor) PlannedMonitor {
			return PlannedMonitor{Name: m.dto.Name, Type: m.dto.Type, Active: m.dto.Active, GroupRef: m.groupRef}
		}),
		Maintenances: each(p.maintenances, func(w Maintenance) string { return w.Title }),
		StatusPages: each(p.pages, func(page plannedPage) PlannedPage {
			return PlannedPage{Title: page.dto.Title, Slug: page.dto.Slug}
		}),
		Incidents: p.incidents(),
	}
}

// incidents are the incidents of the plan's pages, never nil
func (p *importPlan) incidents() []PlannedIncident {
	planned := []PlannedIncident{}
	for _, page := range p.pages {
		for _, incident := range page.incidents {
			planned = append(planned, PlannedIncident{
				Title: incident.Title, Page: page.dto.Title, Public: incident.ResolvedAt == nil && page.dto.Published,
			})
		}
	}
	return planned
}

// each is the list of what fn makes of the items, never nil
func each[T, U any](items []T, fn func(T) U) []U {
	made := make([]U, len(items))
	for i, item := range items {
		made[i] = fn(item)
	}
	return made
}

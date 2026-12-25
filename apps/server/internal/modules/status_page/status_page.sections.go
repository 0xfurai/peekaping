package status_page

// Sections and the order of a page's monitors (PP-40). A page's monitor links hold each monitor's
// position and section. A page shows the monitors in no section first, and then section by section,
// each group in the order of its positions.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"peekaping/internal/modules/monitor_status_page"
	"peekaping/internal/utils"
)

// MaxSectionNameLength is the most characters a section's name has, which its column holds
const MaxSectionNameLength = 150

// InvalidSectionsError is a list of sections that no page can have
type InvalidSectionsError struct{ Reason string }

func (e *InvalidSectionsError) Error() string { return e.Reason }

// CheckSections refuses a section without a name of 1 to MaxSectionNameLength characters that is not
// blank, and a monitor that is listed twice, in one section or in two. It compares the IDs as given.
func CheckSections(sections []StatusPageSectionDTO) error {
	listed := map[string]bool{}
	for i, section := range sections {
		if strings.TrimSpace(section.Name) == "" || utf8.RuneCountInString(section.Name) > MaxSectionNameLength {
			return &InvalidSectionsError{Reason: fmt.Sprintf("section %d needs a name of 1 to %d characters that is not blank", i+1, MaxSectionNameLength)}
		}
		for _, monitorID := range section.MonitorIDs {
			if listed[monitorID] {
				return &InvalidSectionsError{Reason: "a monitor can be in one section only, once"}
			}
			listed[monitorID] = true
		}
	}
	return nil
}

// lowerSections is a copy of the sections with their monitor IDs in lower case, as they are stored
func lowerSections(sections []StatusPageSectionDTO) []StatusPageSectionDTO {
	if sections == nil {
		return nil
	}
	lowered := make([]StatusPageSectionDTO, len(sections))
	for i, section := range sections {
		lowered[i] = StatusPageSectionDTO{Name: section.Name, MonitorIDs: utils.LowerUUIDs(section.MonitorIDs)}
	}
	return lowered
}

// sectionMonitorIDs are the monitors the sections list
func sectionMonitorIDs(sections []StatusPageSectionDTO) []string {
	var ids []string
	for _, section := range sections {
		ids = append(ids, section.MonitorIDs...)
	}
	return ids
}

// inDisplayOrder sorts a page's links, which come in the order of their positions, as the page shows
// them: those in none of the sections first, and then section by section
func inDisplayOrder(links []*monitor_status_page.Model, sections []*Section) []*monitor_status_page.Model {
	place := make(map[string]int, len(sections))
	for i, section := range sections {
		place[section.ID] = i + 1
	}
	ordered := slices.Clone(links)
	slices.SortStableFunc(ordered, func(a, b *monitor_status_page.Model) int {
		return place[a.SectionID] - place[b.SectionID]
	})
	return ordered
}

// describeMonitors is a page's monitors in the order it shows them, and its sections with the
// monitors of each
func describeMonitors(links []*monitor_status_page.Model, sections []*Section) ([]string, []*StatusPageSectionResponseDTO) {
	described := make([]*StatusPageSectionResponseDTO, len(sections))
	bySection := make(map[string]*StatusPageSectionResponseDTO, len(sections))
	for i, section := range sections {
		described[i] = &StatusPageSectionResponseDTO{ID: section.ID, Name: section.Name, MonitorIDs: []string{}}
		bySection[section.ID] = described[i]
	}
	monitorIDs := make([]string, 0, len(links))
	for _, link := range inDisplayOrder(links, sections) {
		monitorIDs = append(monitorIDs, link.MonitorID)
		if section := bySection[link.SectionID]; section != nil {
			section.MonitorIDs = append(section.MonitorIDs, link.MonitorID)
		}
	}
	return monitorIDs, described
}

// placement is where a write puts a monitor: its section, empty for none
type placement struct{ monitorID, sectionID string }

// keepingSections places the listed monitors in their order, each in the section it is in: one the
// page doesn't have is in none
func keepingSections(monitorIDs []string, links []*monitor_status_page.Model) []placement {
	sectionOf := make(map[string]string, len(links))
	for _, link := range links {
		sectionOf[link.MonitorID] = link.SectionID
	}
	placed := map[string]bool{}
	wanted := make([]placement, 0, len(monitorIDs))
	for _, monitorID := range monitorIDs {
		if !placed[monitorID] {
			placed[monitorID] = true
			wanted = append(wanted, placement{monitorID: monitorID, sectionID: sectionOf[monitorID]})
		}
	}
	return wanted
}

// withSections gives the page these sections in place of its own, and places the monitors: those of
// outside that are in no section first, in their order, and then each section's
func (s *ServiceImpl) withSections(ctx context.Context, statusPageID string, sections []StatusPageSectionDTO, outside []string) ([]placement, error) {
	names := make([]string, len(sections))
	for i, section := range sections {
		names[i] = section.Name
	}
	made, err := s.repository.ReplaceSections(ctx, statusPageID, names)
	if err != nil {
		return nil, fmt.Errorf("replace the sections: %w", err)
	}
	inSection := map[string]bool{}
	for _, monitorID := range sectionMonitorIDs(sections) {
		inSection[monitorID] = true
	}
	wanted := keepingSections(slices.DeleteFunc(slices.Clone(outside), func(id string) bool { return inSection[id] }), nil)
	for i, section := range sections {
		for _, monitorID := range section.MonitorIDs {
			wanted = append(wanted, placement{monitorID: monitorID, sectionID: made[i].ID})
		}
	}
	return wanted, nil
}

// syncMonitors changes the page's monitors and sections as an update asks. A list of monitors alone
// is every monitor of the page in order, and leaves the sections. Sections alone replace the page's
// sections and keep its monitors. With both, the page holds what either names. With neither,
// nothing changes.
func (s *ServiceImpl) syncMonitors(ctx context.Context, id string, monitorIDs *[]string, sections *[]StatusPageSectionDTO) error {
	if monitorIDs == nil && sections == nil {
		return nil
	}
	// Held before the reads: what the page has now decides what is written
	if err := s.repository.LockPage(ctx, id); err != nil {
		return err
	}
	links, err := s.monitorStatusPageService.GetMonitorsForStatusPage(ctx, id)
	if err != nil {
		return err
	}
	if sections == nil {
		return s.writeMonitors(ctx, id, links, keepingSections(*monitorIDs, links))
	}

	var outside []string
	if monitorIDs != nil {
		outside = *monitorIDs
	} else {
		// The page keeps its monitors, in the order it shows them now
		current, err := s.repository.FindSections(ctx, id)
		if err != nil {
			return err
		}
		for _, link := range inDisplayOrder(links, current) {
			outside = append(outside, link.MonitorID)
		}
	}
	wanted, err := s.withSections(ctx, id, *sections, outside)
	if err != nil {
		return err
	}
	return s.writeMonitors(ctx, id, links, wanted)
}

// writeMonitors makes the page's links, which are links, hold the wanted monitors and no others,
// each in its section and at its position in the list
func (s *ServiceImpl) writeMonitors(ctx context.Context, id string, links []*monitor_status_page.Model, wanted []placement) error {
	keep := make(map[string]bool, len(wanted))
	for _, w := range wanted {
		keep[w.monitorID] = true
	}
	current := make(map[string]*monitor_status_page.Model, len(links))
	for _, link := range links {
		current[link.MonitorID] = link
		if !keep[link.MonitorID] {
			if err := s.monitorStatusPageService.RemoveMonitorFromStatusPage(ctx, id, link.MonitorID); err != nil {
				return err
			}
		}
	}
	for position, w := range wanted {
		if err := s.writeMonitor(ctx, id, current[w.monitorID], w, position); err != nil {
			return err
		}
	}
	return nil
}

// writeMonitor puts one monitor where it is wanted. link is the one it has, nil for none.
func (s *ServiceImpl) writeMonitor(ctx context.Context, id string, link *monitor_status_page.Model, w placement, position int) error {
	if link == nil {
		if _, err := s.monitorStatusPageService.AddMonitorToStatusPage(ctx, id, w.monitorID, position, true); err != nil {
			return err
		}
		if w.sectionID == "" {
			return nil
		}
	} else if link.SectionID == w.sectionID && link.Order == position {
		return nil
	}
	return s.monitorStatusPageService.PlaceMonitor(ctx, id, w.monitorID, w.sectionID, position)
}

// layoutReads is how often GetLayoutForStatusPage reads a layout that is saved while it reads
const layoutReads = 5

// errLayoutChanging is a page that was saved during each of the reads
var errLayoutChanging = errors.New("the sections of the status page keep changing")

// GetLayoutForStatusPage reads the sections and the links of a page the caller has loaded already,
// both from the same save, the links in the order the page shows them. A save gives every section a
// new ID, so sections that are the same before and after the links were read go with the links. A
// link in a section that isn't among them is of a save in between, which the next one undid.
func (s *ServiceImpl) GetLayoutForStatusPage(ctx context.Context, statusPageID string) ([]*Section, []*monitor_status_page.Model, error) {
	sections, err := s.repository.FindSections(ctx, statusPageID)
	if err != nil {
		return nil, nil, fmt.Errorf("find the sections: %w", err)
	}
	for range layoutReads {
		links, err := s.monitorStatusPageService.GetMonitorsForStatusPage(ctx, statusPageID)
		if err != nil {
			return nil, nil, fmt.Errorf("find the monitors: %w", err)
		}
		after, err := s.repository.FindSections(ctx, statusPageID)
		if err != nil {
			return nil, nil, fmt.Errorf("find the sections: %w", err)
		}
		if sameSections(sections, after) && holdEveryLink(sections, links) {
			return sections, inDisplayOrder(links, sections), nil
		}
		sections = after
	}
	return nil, nil, errLayoutChanging
}

func sameSections(a, b []*Section) bool {
	return slices.EqualFunc(a, b, func(a, b *Section) bool { return a.ID == b.ID })
}

// holdEveryLink is whether each link is in one of the sections, or in none
func holdEveryLink(sections []*Section, links []*monitor_status_page.Model) bool {
	return !slices.ContainsFunc(links, func(link *monitor_status_page.Model) bool {
		return link.SectionID != "" && !slices.ContainsFunc(sections, func(s *Section) bool { return s.ID == link.SectionID })
	})
}

// GetSectionsForStatusPage lists the sections of a page the caller has loaded already, as
// GetMonitorsForStatusPage does its monitors
func (s *ServiceImpl) GetSectionsForStatusPage(ctx context.Context, statusPageID string) ([]*Section, error) {
	return s.repository.FindSections(ctx, statusPageID)
}

// GetMonitorsForStatusPage lists the links of a page the caller has loaded already, in the order the
// page shows them
func (s *ServiceImpl) GetMonitorsForStatusPage(ctx context.Context, statusPageID string) ([]*monitor_status_page.Model, error) {
	links, err := s.monitorStatusPageService.GetMonitorsForStatusPage(ctx, statusPageID)
	if err != nil || !slices.ContainsFunc(links, func(l *monitor_status_page.Model) bool { return l.SectionID != "" }) {
		return links, err
	}
	sections, err := s.repository.FindSections(ctx, statusPageID)
	if err != nil {
		return nil, err
	}
	return inDisplayOrder(links, sections), nil
}

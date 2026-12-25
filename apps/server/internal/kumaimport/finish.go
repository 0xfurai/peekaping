package kumaimport

import (
	"cmp"
	"slices"

	"peekaping/internal/modules/workspaceport"
)

// appendNew appends a ref that isn't there yet
func appendNew(refs []string, ref string) []string {
	if slices.Contains(refs, ref) {
		return refs
	}
	return append(refs, ref)
}

// recordKey names one record of the document
type recordKey struct{ record, ref string }

// leaveOutInvalid takes the records that check finds a problem with out of the document, and every
// link to them, and adds a note for each
func (c *converter) leaveOutInvalid(doc *workspaceport.Document, check Check) {
	bad := map[recordKey]string{}
	for _, p := range check(doc) {
		key := recordKey{p.Record, p.Ref}
		if bad[key] == "" {
			bad[key] = p.Message
		}
	}
	if len(bad) == 0 {
		return
	}
	users := c.channelUsers(doc)
	leaveOut := func(record, ref, name string) bool {
		reason, found := bad[recordKey{record, ref}]
		if !found {
			return false
		}
		note := workspaceport.Change{Kind: NoteSkippedInvalid, Record: record, Ref: ref, Name: name, Reason: reason}
		if record == workspaceport.RecordNotificationChannel {
			note.Monitors = users[ref]
		}
		c.note(note)
		return true
	}
	doc.Tags = slices.DeleteFunc(doc.Tags, func(t workspaceport.Tag) bool { return leaveOut(workspaceport.RecordTag, t.Ref, t.Name) })
	doc.Proxies = slices.DeleteFunc(doc.Proxies, func(p workspaceport.Proxy) bool { return leaveOut(workspaceport.RecordProxy, p.Ref, p.Host) })
	doc.NotificationChannels = slices.DeleteFunc(doc.NotificationChannels, func(n workspaceport.NotificationChannel) bool {
		return leaveOut(workspaceport.RecordNotificationChannel, n.Ref, n.Name)
	})
	doc.Monitors = slices.DeleteFunc(doc.Monitors, func(m workspaceport.Monitor) bool { return leaveOut(workspaceport.RecordMonitor, m.Ref, m.Name) })
	doc.Maintenances = slices.DeleteFunc(doc.Maintenances, func(m workspaceport.Maintenance) bool {
		return leaveOut(workspaceport.RecordMaintenance, m.Ref, m.Title)
	})
	doc.StatusPages = slices.DeleteFunc(doc.StatusPages, func(p workspaceport.StatusPage) bool {
		return leaveOut(workspaceport.RecordStatusPage, p.Ref, p.Title)
	})
	dropLinks(doc, bad)
}

// channelUsers are the names of the monitors that use each channel
func (c *converter) channelUsers(doc *workspaceport.Document) map[string][]string {
	users := map[string][]string{}
	for _, m := range doc.Monitors {
		for _, ref := range m.NotificationChannelRefs {
			users[ref] = append(users[ref], m.Name)
		}
	}
	return users
}

// dropLinks takes the links to the records left out off the others
func dropLinks(doc *workspaceport.Document, bad map[recordKey]string) {
	keep := func(record string, refs []string) []string {
		return slices.DeleteFunc(refs, func(ref string) bool { _, gone := bad[recordKey{record, ref}]; return gone })
	}
	for i := range doc.Monitors {
		m := &doc.Monitors[i]
		m.NotificationChannelRefs = keep(workspaceport.RecordNotificationChannel, m.NotificationChannelRefs)
		m.TagRefs = keep(workspaceport.RecordTag, m.TagRefs)
		if _, gone := bad[recordKey{workspaceport.RecordProxy, m.ProxyRef}]; gone {
			m.ProxyRef = ""
		}
	}
	for i := range doc.Maintenances {
		doc.Maintenances[i].MonitorRefs = keep(workspaceport.RecordMonitor, doc.Maintenances[i].MonitorRefs)
	}
	for i := range doc.StatusPages {
		p := &doc.StatusPages[i]
		p.MonitorRefs = keep(workspaceport.RecordMonitor, p.MonitorRefs)
		for j := range p.Sections {
			p.Sections[j].MonitorRefs = keep(workspaceport.RecordMonitor, p.Sections[j].MonitorRefs)
		}
	}
}

// sortDocument puts the records in the order of an export, by name and then ref. The groups and
// monitors hold their place in Position, and a page's monitors stay in the page's order.
func sortDocument(doc *workspaceport.Document) {
	slices.SortFunc(doc.Tags, func(a, b workspaceport.Tag) int { return byName(a.Name, b.Name, a.Ref, b.Ref) })
	slices.SortFunc(doc.NotificationChannels, func(a, b workspaceport.NotificationChannel) int { return byName(a.Name, b.Name, a.Ref, b.Ref) })
	slices.SortFunc(doc.MonitorGroups, func(a, b workspaceport.MonitorGroup) int { return byName(a.Name, b.Name, a.Ref, b.Ref) })
	slices.SortFunc(doc.Monitors, func(a, b workspaceport.Monitor) int { return byName(a.Name, b.Name, a.Ref, b.Ref) })
	slices.SortFunc(doc.Maintenances, func(a, b workspaceport.Maintenance) int { return byName(a.Title, b.Title, a.Ref, b.Ref) })
	slices.SortFunc(doc.StatusPages, func(a, b workspaceport.StatusPage) int { return byName(a.Title, b.Title, a.Ref, b.Ref) })
}

func byName(nameA, nameB, refA, refB string) int {
	return cmp.Or(cmp.Compare(nameA, nameB), cmp.Compare(refA, refB))
}

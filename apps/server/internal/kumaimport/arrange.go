package kumaimport

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"peekaping/internal/modules/workspaceport"
	"peekaping/internal/version"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// converter builds the document. The kinds of record are made in the order of document(), and each
// may look at what the ones before it made.
type converter struct {
	data  *data
	notes []workspaceport.Change

	// monitorRows holds every row of the monitor table by ref, the groups among them
	monitorRows map[string]row
	// children holds the refs of the monitors and groups in each group, and of the top level under ""
	children map[string][]string
	// parents holds the group of each monitor and group that is in one
	parents map[string]string
	// imported are the refs of the monitors that come over, the groups not among them
	imported map[string]bool
	// names are the names the imported monitors and groups come over with, and Kuma's for the others
	names map[string]string
	// paused is what pausingGroup found for each ref
	paused map[string]string
}

// groupType is the type of the monitor rows that are groups
const groupType = "group"

func newConverter(d *data) *converter {
	c := &converter{
		data: d, monitorRows: map[string]row{}, children: map[string][]string{}, parents: map[string]string{},
		imported: map[string]bool{}, names: map[string]string{}, paused: map[string]string{},
	}
	for _, r := range d.rows("monitor") {
		c.monitorRows[r.ref()] = r
		c.names[r.ref()] = r.text("name")
	}
	c.placeInGroups()
	return c
}

func (c *converter) isGroup(ref string) bool { return c.monitorRows[ref].text("type") == groupType }

// placeInGroups finds the group of every monitor and orders each group as Kuma lists it
func (c *converter) placeInGroups() {
	for _, r := range c.data.rows("monitor") {
		ref, parent := r.ref(), r.text("parent")
		if c.isGroup(parent) && !c.isBelow(parent, ref) {
			c.parents[ref] = parent
		}
	}
	for _, r := range c.data.rows("monitor") {
		c.children[c.parents[r.ref()]] = append(c.children[c.parents[r.ref()]], r.ref())
	}
	order := collate.New(language.Und)
	for _, refs := range c.children {
		slices.SortStableFunc(refs, func(a, b string) int { return c.compare(order, a, b) })
	}
}

// isBelow reports whether ref is the group above, or somewhere inside it. The parents found so far
// hold no loop, so the walk ends.
func (c *converter) isBelow(ref, above string) bool {
	for ref != "" {
		if ref == above {
			return true
		}
		ref = c.parents[ref]
	}
	return false
}

// compare is the order of Kuma's monitor list: the active ones first, the higher weight first, and
// then by name
func (c *converter) compare(order *collate.Collator, a, b string) int {
	if activeA := c.active(a); activeA != c.active(b) {
		if activeA {
			return -1
		}
		return 1
	}
	x, y := c.monitorRows[a], c.monitorRows[b]
	return cmp.Or(cmp.Compare(y.integer("weight"), x.integer("weight")), order.CompareString(x.text("name"), y.text("name")))
}

// active reports whether Kuma runs the monitor: it is active and so is every group it is in
func (c *converter) active(ref string) bool {
	return c.monitorRows[ref].flag("active") && c.pausingGroup(ref) == ""
}

// pausingGroup is the nearest group above the monitor that is paused, or ""
func (c *converter) pausingGroup(ref string) string {
	if group, known := c.paused[ref]; known {
		return group
	}
	group := c.parents[ref]
	if group != "" && c.monitorRows[group].flag("active") {
		group = c.pausingGroup(group)
	}
	c.paused[ref] = group
	return group
}

// monitorsOf are the refs of the imported monitors that a link of Kuma's to ref covers: the monitor
// itself, or for a group every monitor below it
func (c *converter) monitorsOf(ref string) []string {
	if c.imported[ref] {
		return []string{ref}
	}
	if !c.isGroup(ref) {
		return nil
	}
	var refs []string
	for _, child := range c.children[ref] {
		refs = append(refs, c.monitorsOf(child)...)
	}
	return refs
}

func (c *converter) document() *workspaceport.Document {
	doc := &workspaceport.Document{
		Format: workspaceport.FormatName, Version: workspaceport.Version, ExportedAt: time.Now().UTC(), AppVersion: version.Version,
		ContainsSecrets: true, Workspace: workspaceport.Workspace{Name: "Uptime Kuma"},
	}
	doc.MonitorGroups = c.groups()
	doc.Proxies = c.proxies()
	doc.Monitors = c.monitors()
	c.noteDomainExpiry()
	c.linkProxies(doc)
	c.linkChannels(doc)
	c.linkTags(doc)
	doc.Maintenances = c.maintenances()
	doc.StatusPages = c.statusPages()
	doc.Settings = c.settings()
	return doc
}

// maxGroupName is the longest name of a monitor group
const maxGroupName = 150

func (c *converter) groups() []workspaceport.MonitorGroup {
	groups := []workspaceport.MonitorGroup{}
	position := map[string]int{}
	for _, ref := range c.inOrder(c.isGroup) {
		parent := c.parents[ref]
		position[parent]++
		c.names[ref] = c.fitName(workspaceport.RecordMonitorGroup, ref, c.names[ref], "Group", 1, maxGroupName)
		c.noteGroup(ref)
		groups = append(groups, workspaceport.MonitorGroup{Ref: ref, Name: c.names[ref], ParentRef: parent, Position: position[parent]})
	}
	return groups
}

// noteGroup names what a group has in Kuma and not in Peekaping, besides its channels and tags
// (linkChannels, linkTags). Its intervals and retries are only about its own state.
func (c *converter) noteGroup(ref string) {
	about := c.about(workspaceport.RecordMonitorGroup, ref, c.names[ref])
	if c.monitorRows[ref].text("description") != "" {
		about.dropped("description", "")
	}
	if c.monitorRows[ref].flag("upside_down") {
		about.dropped("upside_down", "true")
	}
}

// inOrder walks the tree from the top level down and returns the refs that keep passes, each
// container's in its order
func (c *converter) inOrder(keep func(ref string) bool) []string {
	var refs []string
	queue := []string{""}
	for i := 0; i < len(queue); i++ {
		for _, ref := range c.children[queue[i]] {
			if keep(ref) {
				refs = append(refs, ref)
			}
			if c.isGroup(ref) {
				queue = append(queue, ref)
			}
		}
	}
	return refs
}

// monitors maps the monitors and puts them in their groups
func (c *converter) monitors() []workspaceport.Monitor {
	monitors := []workspaceport.Monitor{}
	position := map[string]int{}
	for _, ref := range c.inOrder(func(ref string) bool { return !c.isGroup(ref) }) {
		m, ok := c.monitor(c.monitorRows[ref])
		if !ok {
			continue
		}
		c.imported[ref] = true
		c.names[ref] = m.Name
		m.Active = c.active(ref) && !pendingManual(c.monitorRows[ref])
		if group := c.pausingGroup(ref); group != "" && c.monitorRows[ref].flag("active") {
			c.about(workspaceport.RecordMonitor, ref, m.Name).add(NotePausedByGroup, c.names[group], "", "")
		}
		m.GroupRef = c.parents[ref]
		position[m.GroupRef]++
		m.Position = position[m.GroupRef]
		m.NotificationChannelRefs, m.TagRefs = []string{}, []string{}
		monitors = append(monitors, m)
	}
	return monitors
}

// monitorsByRef are pointers to the monitors of the document
func monitorsByRef(doc *workspaceport.Document) map[string]*workspaceport.Monitor {
	byRef := make(map[string]*workspaceport.Monitor, len(doc.Monitors))
	for i := range doc.Monitors {
		byRef[doc.Monitors[i].Ref] = &doc.Monitors[i]
	}
	return byRef
}

// linkProxies gives each monitor its proxy. Only the HTTP types of Kuma use one, and a proxy that
// is switched off is not used.
func (c *converter) linkProxies(doc *workspaceport.Document) {
	known := map[string]bool{}
	for _, p := range doc.Proxies {
		known[p.Ref] = true
	}
	for i := range doc.Monitors {
		m := &doc.Monitors[i]
		if ref := c.monitorRows[m.Ref].text("proxy_id"); known[ref] && usesProxy(m.Type) {
			m.ProxyRef = ref
		}
	}
}

// usesProxy reports whether monitors of the type go through a proxy, in Kuma and in Peekaping
func usesProxy(monitorType string) bool { return strings.HasPrefix(monitorType, "http") }

// linkChannels maps the channels and links the monitors to them. A channel that stays behind names
// the monitors that used it. A channel on a group told of the group's own state, which a group of
// Peekaping doesn't have.
func (c *converter) linkChannels(doc *workspaceport.Document) {
	doc.NotificationChannels = []workspaceport.NotificationChannel{}
	names, users := map[string]string{}, c.channelLinks()
	for _, r := range c.data.rows("notification") {
		channel, skipped := c.channel(r)
		if skipped != nil {
			skipped.Monitors = users[r.ref()]
			c.note(*skipped)
			continue
		}
		names[r.ref()] = channel.Name
		doc.NotificationChannels = append(doc.NotificationChannels, channel)
	}
	monitors := monitorsByRef(doc)
	for _, link := range c.data.rows("monitor_notification") {
		monitorRef, channelRef := link.text("monitor_id"), link.text("notification_id")
		if names[channelRef] == "" {
			continue
		}
		if m := monitors[monitorRef]; m != nil {
			m.NotificationChannelRefs = appendNew(m.NotificationChannelRefs, channelRef)
		} else if c.isGroup(monitorRef) {
			c.about(workspaceport.RecordMonitorGroup, monitorRef, c.names[monitorRef]).dropped("notification", names[channelRef])
		}
	}
}

// channelLinks are the names of the monitors and groups that use each channel in Kuma, sorted
func (c *converter) channelLinks() map[string][]string {
	users := map[string][]string{}
	for _, link := range c.data.rows("monitor_notification") {
		if ref := link.text("monitor_id"); c.monitorRows[ref] != nil {
			channel := link.text("notification_id")
			users[channel] = append(users[channel], c.names[ref])
		}
	}
	for channel := range users {
		slices.Sort(users[channel])
		users[channel] = slices.Compact(users[channel])
	}
	return users
}

// noteDomainExpiry says once that Kuma's warning of an expiring domain stays behind. Kuma's form
// turns it on for every new monitor, so a note on each would say nothing.
func (c *converter) noteDomainExpiry() {
	n := 0
	for ref := range c.imported {
		if c.monitorRows[ref].flag("domain_expiry_notification") {
			n++
		}
	}
	if n > 0 {
		c.about(workspaceport.RecordSettings, "", "").dropped("domain_expiry_notification", strconv.Itoa(n))
	}
}

// fitName makes a name fit: spaces around it are cut, one shorter than shortest gets kind added, and
// one longer than longest (0 for no limit) is cut. Each but the spaces adds a note.
func (c *converter) fitName(record, ref, name, kind string, shortest, longest int) string {
	fitted := strings.TrimSpace(name)
	if utf8.RuneCountInString(fitted) < shortest {
		fitted = strings.TrimSpace(fitted + " " + kind)
	}
	if runes := []rune(fitted); longest > 0 && len(runes) > longest {
		fitted = strings.TrimSpace(string(runes[:longest]))
	}
	if fitted != strings.TrimSpace(name) {
		c.about(record, ref, fitted).add(NoteNameChanged, "", name, fitted)
	}
	return fitted
}

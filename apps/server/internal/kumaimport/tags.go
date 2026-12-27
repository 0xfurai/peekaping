package kumaimport

import (
	"regexp"
	"strings"

	"peekaping/internal/modules/workspaceport"
)

const (
	maxTagName = 100
	// fallbackTagColor is the color of a tag whose color in Kuma isn't one
	fallbackTagColor = "#4B5563"
)

var hexColor = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3,4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)

// tagSet makes the document's tags. A tag of Kuma has a value on each monitor ("env" is "prod" on
// one and "dev" on another), and a tag of Peekaping only a name, so each value in use is a tag of
// its own, "env: prod". Kuma may have several tags of one name, and Peekaping has one.
type tagSet struct {
	c      *converter
	tags   []workspaceport.Tag
	byName map[string]string
}

// ref is the ref of the tag for Kuma's tag r with the value, which is made if it isn't there yet
func (s *tagSet) ref(r row, value string) string {
	name, ref := strings.TrimSpace(r.text("name")), r.ref()
	if value = strings.TrimSpace(value); value != "" {
		name, ref = name+": "+value, ref+":"+value
	}
	if have := s.byName[name]; have != "" {
		return have
	}
	fitted := s.c.fitName(workspaceport.RecordTag, ref, name, "Tag", 1, maxTagName)
	if have := s.byName[fitted]; have != "" {
		s.byName[name] = have
		return have
	}
	color := r.text("color")
	if !hexColor.MatchString(color) {
		s.c.about(workspaceport.RecordTag, ref, fitted).changed("color", color, fallbackTagColor)
		color = fallbackTagColor
	}
	s.byName[name], s.byName[fitted] = ref, ref
	s.tags = append(s.tags, workspaceport.Tag{Ref: ref, Name: fitted, Color: color})
	return ref
}

// linkTags makes the tags and links the monitors to them. A tag that no monitor has comes over by
// its name alone.
func (c *converter) linkTags(doc *workspaceport.Document) {
	set := &tagSet{c: c, tags: []workspaceport.Tag{}, byName: map[string]string{}}
	rows, used := map[string]row{}, map[string]bool{}
	for _, r := range c.data.rows("tag") {
		rows[r.ref()] = r
	}
	monitors := monitorsByRef(doc)
	for _, link := range c.data.rows("monitor_tag") {
		monitorRef, tag := link.text("monitor_id"), rows[link.text("tag_id")]
		if tag == nil {
			continue
		}
		if c.isGroup(monitorRef) {
			c.about(workspaceport.RecordMonitorGroup, monitorRef, c.names[monitorRef]).dropped("tag", tag.text("name"))
			continue
		}
		if m := monitors[monitorRef]; m != nil {
			used[tag.ref()] = true
			m.TagRefs = appendNew(m.TagRefs, set.ref(tag, link.text("value")))
		}
	}
	for _, r := range c.data.rows("tag") {
		if !used[r.ref()] {
			set.ref(r, "")
		}
	}
	doc.Tags = set.tags
}

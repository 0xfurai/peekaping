package workspaceport

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"peekaping/internal/modules/monitor"
	"peekaping/internal/modules/status_page"
	"peekaping/internal/modules/workspace"
)

// ImportPath is the route of an import, under /api/v1
const ImportPath = "workspace/import"

// MaxImportBody is the most an import request may send, 16 MiB: more than the API's 1 MiB for any
// other route, since a workspace's whole setup is one file
const MaxImportBody = 16 << 20

// importPlan is a document fitted to the workspace and the install: the records that will be
// written, and what was changed or left out on the way. A record that is left out is in no list,
// and nothing in the file is linked to it.
type importPlan struct {
	settings settingsPlan
	// reusedTags maps the ref of a file's tag to the ID of the tag of that name that the workspace has
	reusedTags   map[string]string
	tags         []Tag
	proxies      []Proxy
	channels     []NotificationChannel
	groups       []MonitorGroup
	monitors     []plannedMonitor
	maintenances []Maintenance
	pages        []plannedPage
	changes      []Change
	replaced     []Change
}

// settingsPlan holds the settings to store: 0 and nil leave a setting as it is
type settingsPlan struct {
	retentionDays int
	certDays      []int
}

// ErrSettingsChanged is an import whose caller saw other settings replaced in the preview than it
// would replace now. A shorter retention period deletes history, so it takes a new look.
var ErrSettingsChanged = errors.New("the settings of the workspace have changed since the preview")

// replaced names each setting of the workspace that gets another value: what it was is lost, and a
// shorter period deletes history
func (p settingsPlan) replaced(current Settings) []Change {
	var changes []Change
	if days := p.retentionDays; days != 0 && days != current.DataRetentionDays {
		changes = append(changes, Change{Kind: ChangeRetentionReplaced, Record: RecordSettings, Name: "dataRetentionDays", From: strconv.Itoa(current.DataRetentionDays), To: strconv.Itoa(days)})
	}
	if days := p.certDays; days != nil && !slices.Equal(days, current.CertExpiryNotifyDays) {
		changes = append(changes, Change{Kind: ChangeCertDaysReplaced, Record: RecordSettings, Name: "certExpiryNotifyDays", From: joinDays(current.CertExpiryNotifyDays), To: joinDays(days)})
	}
	return changes
}

// joinDays writes days as "7, 14, 21"
func joinDays(days []int) string { return strings.Join(each(days, strconv.Itoa), ", ") }

// summary writes the replaced settings as one text, "" for none, to tell whether they are the same
func summary(replaced []Change) string {
	return strings.Join(each(replaced, func(c Change) string { return c.Name + ": " + c.From + " > " + c.To }), "; ")
}

// plannedMonitor is a monitor as the service will create it. Its links are refs of the file, which
// the write turns into the IDs of the records it made.
type plannedMonitor struct {
	ref         string
	dto         *monitor.CreateUpdateDto
	proxyRef    string
	channelRefs []string
	tagRefs     []string
	groupRef    string
	position    int
}

type plannedPage struct {
	ref         string
	dto         *status_page.CreateStatusPageDTO
	monitorRefs []string
	sections    []StatusPageSection
	incidents   []StatusPageIncident
}

func (p *importPlan) add(change Change) { p.changes = append(p.changes, change) }

// plan checks the document and fits it to the workspace of the context, for an owner of it. It
// writes nothing.
func (s *ServiceImpl) plan(ctx context.Context, doc *Document) (workspace.ID, *importPlan, error) {
	id, err := owner(ctx)
	if err != nil {
		return "", nil, err
	}
	var found problems
	s.checkFile(doc, &found)
	plan, err := s.fit(ctx, id, doc, &found)
	if err != nil {
		return "", nil, err
	}
	if len(found) > 0 {
		return "", nil, &InvalidFileError{Problems: found}
	}
	return id, plan, nil
}

func (s *ServiceImpl) Import(ctx context.Context, userID string, doc *Document, seen *string) (*ImportResult, error) {
	id, plan, err := s.plan(ctx, doc)
	if err != nil {
		return nil, err
	}
	result, created, err := s.write(ctx, id, userID, plan, seen)
	if err != nil {
		return nil, err
	}
	// The monitors are in the database now, so a listener that loads one finds it and its links
	s.deps.MonitorService.PublishCreated(ctx, created)
	return result, nil
}

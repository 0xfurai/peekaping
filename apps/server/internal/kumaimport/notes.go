package kumaimport

import "peekaping/internal/modules/workspaceport"

// The kinds of note. They share the report of an import with the changes of workspaceport, and the
// web app has a text for each.
const (
	// NoteMonitorSkippedType is a monitor of a type Peekaping doesn't have; Reason is the type
	NoteMonitorSkippedType = "kuma_monitor_skipped_type"
	// NoteMonitorSkippedUpsideDown is a monitor in Kuma's upside down mode, which would alert the wrong way round
	NoteMonitorSkippedUpsideDown = "kuma_monitor_skipped_upside_down"
	// NoteSkippedInvalid is a record of any kind that Peekaping can't take; Reason says why
	NoteSkippedInvalid = "kuma_skipped_invalid"
	// NoteChannelSkippedProvider is a channel of a provider Peekaping doesn't have; Reason is Kuma's
	// name of the provider and Monitors are the monitors that used it
	NoteChannelSkippedProvider = "kuma_channel_skipped_provider"
	// NoteMaintenanceSkipped is a maintenance window that has no equivalent; Reason says why
	NoteMaintenanceSkipped = "kuma_maintenance_skipped"
	// NoteSettingDropped is a setting Peekaping doesn't have; Reason is the setting's column or key in
	// Kuma, and From its value unless it can hold a secret
	NoteSettingDropped = "kuma_setting_dropped"
	// NoteValueChanged is a value that Peekaping stores differently; Reason is the field
	NoteValueChanged = "kuma_value_changed"
	// NoteNameChanged is a name that was too short, too long or missing
	NoteNameChanged = "kuma_name_changed"
	// NotePausedByGroup is a monitor that comes over paused, since its group in Kuma is; Reason is the group
	NotePausedByGroup = "kuma_paused_by_group"
	// NotePushURL is a push monitor: its token stays and its URL's host has to be changed in whatever calls it
	NotePushURL = "kuma_push_url"
	// NoteNotImported is a kind of record that doesn't come over at all; Reason is Kuma's table and
	// From how many there are
	NoteNotImported = "kuma_not_imported"
)

func (c *converter) note(change workspaceport.Change) { c.notes = append(c.notes, change) }

// about starts the notes on one record
type about struct {
	c                 *converter
	record, ref, name string
}

func (c *converter) about(record, ref, name string) about { return about{c, record, ref, name} }

// add adds a note of the kind. Never give it a secret: the notes are shown and may be logged.
func (a about) add(kind, reason, from, to string) {
	a.c.note(workspaceport.Change{Kind: kind, Record: a.record, Ref: a.ref, Name: a.name, Reason: reason, From: from, To: to})
}

// dropped is a setting that has no place in Peekaping, with its value in Kuma. Give no value for a
// setting that can hold a secret.
func (a about) dropped(setting, value string) { a.add(NoteSettingDropped, setting, value, "") }

// changed is a value that is stored differently
func (a about) changed(field, from, to string) { a.add(NoteValueChanged, field, from, to) }

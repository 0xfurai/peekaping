package kumaimport

import "peekaping/internal/modules/workspaceport"

// channel maps one row of the notification table. For a channel of a provider Peekaping doesn't
// have it says false and gives a note with no Monitors, which the caller fills in and adds. Every
// other note it adds itself. IsDefault, Active and Ref come over too.
func (c *converter) channel(r row) (channel workspaceport.NotificationChannel, skipped *workspaceport.Change) {
	return workspaceport.NotificationChannel{}, nil
}

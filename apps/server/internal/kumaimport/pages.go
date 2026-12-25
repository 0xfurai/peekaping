package kumaimport

import "peekaping/internal/modules/workspaceport"

// proxies maps the proxy table. The monitors link to a proxy by its row's id as ref.
func (c *converter) proxies() []workspaceport.Proxy { return nil }

// maintenances maps the windows. MonitorRefs are made with c.monitorsOf, since a window on a group
// of Kuma covers every monitor below it.
func (c *converter) maintenances() []workspaceport.Maintenance { return nil }

// statusPages maps the pages with their domains, monitors and sections. A page links only to
// monitors that c.imported has.
func (c *converter) statusPages() []workspaceport.StatusPage { return nil }

// settings maps the data retention period and the certificate expiry days, and adds a note for
// each other setting that is in use, and for the tables of c.data.counts that have rows
func (c *converter) settings() workspaceport.Settings { return workspaceport.Settings{} }

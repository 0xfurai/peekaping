package kumaimporthttp

import (
	"net/http"
	"time"

	"peekaping/internal/httpx"
	"peekaping/internal/limits"
	"peekaping/internal/modules/workspace/workspacehttp"
	"peekaping/internal/modules/workspaceport"
	"peekaping/internal/utils"

	"go.uber.org/dig"
)

// Path is the route of the import, under /api/v1
const Path = workspaceport.ImportPath + "/kuma"

// A client may pause for uploadIdle while it sends the file, and has uploadTotal for all of it: a
// file of 1 GiB at 5 Mbit/s
const (
	uploadIdle  = 30 * time.Second
	uploadTotal = 30 * time.Minute
)

type Route struct{ middleware workspacehttp.RouteAuth }

func NewRoute(middleware workspacehttp.RouteAuth) *Route { return &Route{middleware: middleware} }

func RegisterDependencies(container *dig.Container) error {
	return utils.Provide(container, NewController, NewRoute)
}

func (r *Route) ConnectRoute(router *httpx.Router, controller *Controller) {
	// Like the import of a workspace document, a user's own act: an API key has no user, so it can't
	group := router.Group(Path)
	group.Use(r.middleware.WorkspaceJWTAuth())
	group.DocumentWorkspace()
	httpx.Register(group, "POST", "", httpx.Operation{
		Summary:     "Import an Uptime Kuma database",
		Description: "An owner of the workspace uploads the kuma.db file of an Uptime Kuma 2.x or 3.0 install, and its monitors, groups, tags, notification channels, proxies, maintenance windows and status pages are added to the workspace in one transaction, beside the records there. The body is the file as it is. Stop Uptime Kuma before you copy the file: its newest changes can be in kuma.db-wal, which isn't read. With preview=true nothing changes, and the answer is what the import would do, with the records by name. The server doesn't keep the file: to import after a preview, send it again, with the replaces of the preview, so that settings changed in the meantime are not replaced unseen (409, KUMA_SETTINGS_CHANGED). Everything that comes over changed, or not at all, is listed in changes: the kinds that start with kuma_ are about what Peekaping has no equivalent for, such as a monitor of a type it doesn't have or a channel of a provider it doesn't have, with the monitors that used it; the others are those of the workspace import. The heartbeat history, the users and the API keys don't come over. A file that is no Uptime Kuma database (NOT_KUMA_DATABASE), is damaged (KUMA_DATABASE_DAMAGED), is from Uptime Kuma 1.x (KUMA_VERSION_NOT_SUPPORTED) or holds too large a setup (KUMA_SETUP_TOO_LARGE) is refused with 400. The file may be up to KUMA_IMPORT_MAX_MB, 1024 MiB by default. Each API server reads one file at a time, and answers 429 meanwhile. Only a signed-in owner may import: an admin or a member is refused (403), and so is an API key (401).",
		Tags:        []string{"workspace"}, DefaultStatus: http.StatusOK, Security: httpx.JWTOnly,
		Responses: map[string]*httpx.Response{
			"400": httpx.ErrorVariants[workspaceport.ImportRejectedResponse](),
			"409": httpx.ErrorVariants[workspaceport.ImportRejectedResponse](),
			"403": httpx.ErrorVariants[limits.ReachedResponse](),
		},
		Errors: []int{http.StatusUnauthorized, http.StatusNotFound, http.StatusRequestTimeout, http.StatusRequestEntityTooLarge, http.StatusTooManyRequests, http.StatusInternalServerError},
	}, controller.Import, httpx.SlowBody(uploadIdle, uploadTotal))
}

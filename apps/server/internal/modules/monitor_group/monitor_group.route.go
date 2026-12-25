package monitor_group

import (
	"net/http"

	"peekaping/internal/httpx"
	"peekaping/internal/limits"
	"peekaping/internal/modules/middleware"
)

type Route struct {
	controller *Controller
	middleware *middleware.AuthChain
}

func NewRoute(controller *Controller, middleware *middleware.AuthChain) *Route {
	return &Route{controller, middleware}
}

func (r *Route) ConnectRoute(rg *httpx.Router, controller *Controller) {
	router := rg.Group("monitor-groups")

	router.Use(r.middleware.WorkspaceAuth())
	router.DocumentWorkspace()

	operation := func(summary string, status int, errors ...int) httpx.Operation {
		return httpx.Operation{Summary: summary, Tags: []string{"monitor-group"}, DefaultStatus: status, Security: httpx.SharedAuth, Errors: append(errors, http.StatusInternalServerError, http.StatusUnauthorized)}
	}

	httpx.Register(router, "GET", "", operation("Get monitor groups", http.StatusOK), controller.FindAll)
	httpx.Register(router, "POST", "", operation("Create monitor group", http.StatusCreated, http.StatusBadRequest), controller.Create)
	httpx.Register(router, "GET", "{id}", operation("Get monitor group by ID", http.StatusOK, http.StatusNotFound), controller.FindByID)
	httpx.Register(router, "PATCH", "{id}", operation("Update monitor group", http.StatusOK, http.StatusBadRequest, http.StatusNotFound), controller.UpdatePartial)
	httpx.Register(router, "DELETE", "{id}", operation("Delete monitor group", http.StatusOK, http.StatusNotFound), controller.Delete)
	httpx.Register(router, "POST", "{id}/move", operation("Move monitor group into a group and order it", http.StatusOK, http.StatusBadRequest, http.StatusNotFound), controller.Move)
	httpx.Register(router, "POST", "{id}/pause", operation("Pause every monitor in a monitor group", http.StatusOK, http.StatusNotFound), controller.Pause)
	resume := operation("Resume every monitor in a monitor group", http.StatusOK, http.StatusNotFound)
	resume.Responses = map[string]*httpx.Response{"403": httpx.ErrorVariants[limits.ReachedResponse]()}
	httpx.Register(router, "POST", "{id}/resume", resume, controller.Resume)
}

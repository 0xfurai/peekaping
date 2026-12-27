package monitor

import (
	"net/http"
	"peekaping/internal/httpx"
	"peekaping/internal/limits"
	"peekaping/internal/modules/middleware"
	"peekaping/internal/utils"
)

type MonitorRoute struct {
	monitorController *MonitorController
	middleware        *middleware.AuthChain
}

func NewMonitorRoute(
	monitorController *MonitorController,
	middleware *middleware.AuthChain,
) *MonitorRoute {
	return &MonitorRoute{
		monitorController,
		middleware,
	}
}

func (uc *MonitorRoute) ConnectRoute(
	rg *httpx.Router,
	monitorController *MonitorController,
) {
	router := rg.Group("monitors")
	router.Use(uc.middleware.WorkspaceAuth())
	router.DocumentWorkspace()

	httpx.Register(router, "GET", "", httpx.Operation{Summary: "Get monitors", Tags: []string{"monitor"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusBadRequest, http.StatusInternalServerError, http.StatusUnauthorized}}, uc.monitorController.FindAll)
	httpx.Register(router, "GET", "batch", httpx.Operation{Summary: "Get monitors by IDs", Tags: []string{"monitor"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusBadRequest, http.StatusInternalServerError, http.StatusUnauthorized}}, uc.monitorController.FindByIDs)
	httpx.Register(router, "POST", "", httpx.Operation{Summary: "Create monitor", Responses: map[string]*httpx.Response{"400": httpx.ErrorVariants4[PushTokenErrorResponse, MonitorTypeDisabledResponse, utils.TargetNotAllowedResponse, IntervalTooShortResponse](), "403": httpx.ErrorVariants[limits.ReachedResponse]()}, Tags: []string{"monitor"}, DefaultStatus: http.StatusCreated, Security: httpx.SharedAuth, Errors: []int{http.StatusBadRequest, http.StatusInternalServerError, http.StatusUnauthorized}}, uc.monitorController.Create)
	httpx.Register(router, "GET", "{id}", httpx.Operation{Summary: "Get monitor by ID", Tags: []string{"monitor"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusInternalServerError, http.StatusNotFound, http.StatusUnauthorized}}, uc.monitorController.FindByID)
	httpx.Register(router, "PUT", "{id}", httpx.Operation{Summary: "Update monitor", Responses: map[string]*httpx.Response{"400": httpx.ErrorVariants4[PushTokenErrorResponse, MonitorTypeDisabledResponse, utils.TargetNotAllowedResponse, IntervalTooShortResponse](), "403": httpx.ErrorVariants[limits.ReachedResponse]()}, Tags: []string{"monitor"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusInternalServerError, http.StatusUnauthorized}}, uc.monitorController.UpdateFull)
	httpx.Register(router, "PATCH", "{id}", httpx.Operation{Summary: "Update monitor", Responses: map[string]*httpx.Response{"400": httpx.ErrorVariants4[PushTokenErrorResponse, MonitorTypeDisabledResponse, utils.TargetNotAllowedResponse, IntervalTooShortResponse](), "403": httpx.ErrorVariants[limits.ReachedResponse]()}, Tags: []string{"monitor"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusNotFound, http.StatusBadRequest, http.StatusInternalServerError, http.StatusUnauthorized}}, uc.monitorController.UpdatePartial)
	httpx.Register(router, "DELETE", "{id}", httpx.Operation{Summary: "Delete monitor", Tags: []string{"monitor"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusNotFound, http.StatusInternalServerError, http.StatusUnauthorized}}, uc.monitorController.Delete)
	httpx.Register(router, "POST", "{id}/move", httpx.Operation{Summary: "Move monitor into a group and order it", Tags: []string{"monitor"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusInternalServerError, http.StatusUnauthorized}}, uc.monitorController.Move)
	httpx.Register(router, "POST", "{id}/reset", httpx.Operation{Summary: "Reset monitor data (heartbeats and stats)", Tags: []string{"monitor"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusNotFound, http.StatusInternalServerError, http.StatusUnauthorized}}, uc.monitorController.ResetMonitorData)
	httpx.Register(router, "GET", "{id}/heartbeats", httpx.Operation{Summary: "Get paginated heartbeats for a monitor", Tags: []string{"monitor"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusNotFound, http.StatusBadRequest, http.StatusInternalServerError, http.StatusUnauthorized}}, uc.monitorController.FindByMonitorIDPaginated)
	httpx.Register(router, "GET", "{id}/stats/uptime", httpx.Operation{Summary: "Get monitor uptime stats (24h, 30d, 365d)", Tags: []string{"monitor"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusNotFound, http.StatusInternalServerError, http.StatusUnauthorized}}, uc.monitorController.GetUptimeStats)
	httpx.Register(router, "GET", "{id}/stats/points", httpx.Operation{Summary: "Get monitor stat points (ping/up/down) from stats tables", Tags: []string{"monitor"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusNotFound, http.StatusBadRequest, http.StatusInternalServerError, http.StatusUnauthorized}}, uc.monitorController.GetStatPoints)
	httpx.Register(router, "GET", "{id}/tls", httpx.Operation{Summary: "Get monitor TLS certificate information", Tags: []string{"monitor"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusNotFound, http.StatusInternalServerError, http.StatusUnauthorized}}, uc.monitorController.GetTLSInfo)
	httpx.Register(router, "GET", "{id}/domain-expiry", httpx.Operation{Summary: "Get when the domain of a monitor's target expires", Description: "The data is null until the domain was looked up, which happens within a minute or so of turning domain_expiry_notification on. It stays as it was last read when the setting is turned off.", Tags: []string{"monitor"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusNotFound, http.StatusInternalServerError, http.StatusUnauthorized}}, uc.monitorController.GetDomainExpiry)
}

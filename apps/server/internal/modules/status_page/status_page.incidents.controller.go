package status_page

import (
	"context"
	"errors"
	"net/http"

	"peekaping/internal/httpx"
	"peekaping/internal/modules/workspace/workspacehttp"
	"peekaping/internal/utils"
)

type StatusPageIncidentsParams struct {
	Id string `path:"id" doc:"Status Page ID" required:"true"`
}

type StatusPageIncidentParams struct {
	Id         string `path:"id" doc:"Status Page ID" required:"true"`
	IncidentId string `path:"incidentId" doc:"Incident ID" required:"true"`
}

type FindIncidentsInput = httpx.Input[httpx.NoBody, StatusPageIncidentsParams]
type CreateIncidentInput = httpx.Input[CreateIncidentDTO, StatusPageIncidentsParams]
type UpdateIncidentInput = httpx.Input[UpdateIncidentDTO, StatusPageIncidentParams]
type DeleteIncidentInput = httpx.Input[httpx.NoBody, StatusPageIncidentParams]

// FindIncidents answers every incident of a page of the request's workspace, resolved ones included
func (c *Controller) FindIncidents(ctx context.Context, input *FindIncidentsInput) (*httpx.Output[utils.ApiResponse[[]*Incident]], error) {
	workspaceID, err := workspacehttp.Scope(ctx)
	if err != nil {
		return nil, err
	}
	id := input.Request.PathValue("id")
	incidents, err := c.incidents.List(ctx, workspaceID, id)
	if err != nil {
		return nil, c.incidentFailure(err, "Failed to get the incidents of a status page", id)
	}
	return httpx.Reply(http.StatusOK, utils.NewSuccessResponse("success", incidents))
}

func (c *Controller) CreateIncident(ctx context.Context, input *CreateIncidentInput) (*httpx.Output[utils.ApiResponse[*Incident]], error) {
	workspaceID, err := workspacehttp.Scope(ctx)
	if err != nil {
		return nil, err
	}
	dto, err := input.Decode()
	if err != nil {
		return nil, httpx.Fail(http.StatusBadRequest, utils.NewFailResponse(err.Error()))
	}
	id := input.Request.PathValue("id")
	incident, err := c.incidents.Create(ctx, workspaceID, id, &dto)
	if err != nil {
		return nil, c.incidentFailure(err, "Failed to create an incident of a status page", id)
	}
	return httpx.Reply(http.StatusCreated, utils.NewSuccessResponse("Incident created successfully", incident))
}

func (c *Controller) UpdateIncident(ctx context.Context, input *UpdateIncidentInput) (*httpx.Output[utils.ApiResponse[*Incident]], error) {
	workspaceID, err := workspacehttp.Scope(ctx)
	if err != nil {
		return nil, err
	}
	dto, err := input.Decode()
	if err != nil {
		return nil, httpx.Fail(http.StatusBadRequest, utils.NewFailResponse(err.Error()))
	}
	id := input.Request.PathValue("id")
	incident, err := c.incidents.Update(ctx, workspaceID, id, input.Request.PathValue("incidentId"), &dto)
	if err != nil {
		return nil, c.incidentFailure(err, "Failed to update an incident of a status page", id)
	}
	return httpx.Reply(http.StatusOK, utils.NewSuccessResponse("Incident updated successfully", incident))
}

func (c *Controller) DeleteIncident(ctx context.Context, input *DeleteIncidentInput) (*httpx.Output[utils.ApiResponse[any]], error) {
	workspaceID, err := workspacehttp.Scope(ctx)
	if err != nil {
		return nil, err
	}
	id := input.Request.PathValue("id")
	if err := c.incidents.Delete(ctx, workspaceID, id, input.Request.PathValue("incidentId")); err != nil {
		return nil, c.incidentFailure(err, "Failed to delete an incident of a status page", id)
	}
	return httpx.Reply(http.StatusOK, utils.NewSuccessResponse[any]("Incident deleted successfully", nil))
}

// incidentFailure is the answer for a failed incident request: 404 for a page that isn't in the
// workspace and for an incident the page doesn't have, 400 for an invalid one, and otherwise 500
func (c *Controller) incidentFailure(err error, message, id string) error {
	if errors.Is(err, ErrNotFound) {
		return statusPageNotFoundResponse()
	}
	if errors.Is(err, ErrIncidentNotFound) {
		return httpx.Fail(http.StatusNotFound, utils.NewFailResponse("Incident not found"))
	}
	var invalid *InvalidIncidentError
	if errors.As(err, &invalid) {
		return httpx.Fail(http.StatusBadRequest, utils.NewFailResponse(invalid.Error()))
	}
	c.logger.Errorw(message, "error", err, "id", id)
	return httpx.Fail(http.StatusInternalServerError, utils.NewFailResponse("Internal server error"))
}

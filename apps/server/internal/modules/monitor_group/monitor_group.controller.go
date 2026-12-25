package monitor_group

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"peekaping/internal/httpx"
	"peekaping/internal/limits"
	"peekaping/internal/modules/shared"
	"peekaping/internal/modules/workspace/workspacehttp"
	"peekaping/internal/utils"
	"peekaping/internal/validation"

	"go.uber.org/zap"
)

type Controller struct {
	service Service
	logger  *zap.SugaredLogger
}

func NewController(service Service, logger *zap.SugaredLogger) *Controller {
	return &Controller{service: service, logger: logger.Named("[monitor-group-controller]")}
}

type groupResponse = *httpx.Output[utils.ApiResponse[*Model]]

// fail turns the error of the service into its answer: 404 for the group in the path, 400 for what
// the body asks that can't be done, 403 for a limit that is reached, and 500 for anything else
func (c *Controller) fail(action string, err error) error {
	var reached *limits.ReachedError
	switch {
	case errors.As(err, &reached):
		return limits.Fail(reached)
	case errors.Is(err, ErrNotFound):
		return httpx.Fail(http.StatusNotFound, utils.NewFailResponse("Monitor group not found"))
	case errors.Is(err, ErrParentNotFound):
		return badRequest("Monitor group not found")
	case errors.Is(err, shared.ErrTwoNeighbours), errors.Is(err, shared.ErrNotANeighbour):
		return badRequest(err.Error())
	case errors.Is(err, ErrCycle):
		return badRequest("A group can't be put inside itself or inside a group within it")
	}
	c.logger.Errorw("Failed to "+action+" monitor group", "error", err)
	return httpx.Fail(http.StatusInternalServerError, utils.NewFailResponse("Internal server error"))
}

func badRequest(message string) error {
	return httpx.Fail(http.StatusBadRequest, utils.NewFailResponse(message))
}

// valid is the 400 for a body that fails its rules, and for a name that is blank
func valid(body any, name *string) error {
	if err := validation.Validate.Struct(body); err != nil {
		return badRequest(err.Error())
	}
	if name != nil && strings.TrimSpace(*name) == "" {
		return badRequest("The name can't be blank")
	}
	return nil
}

func reply(status int, message string, group *Model) (groupResponse, error) {
	return httpx.Reply(status, utils.NewSuccessResponse(message, group))
}

func (c *Controller) FindAll(ctx context.Context, _ *FindAllInput) (*httpx.Output[utils.ApiResponse[[]*Model]], error) {
	workspaceID, err := workspacehttp.Scope(ctx)
	if err != nil {
		return nil, err
	}
	groups, err := c.service.FindAll(ctx, workspaceID)
	if err != nil {
		return nil, c.fail("list", err)
	}
	return httpx.Reply(http.StatusOK, utils.NewSuccessResponse("success", groups))
}

func (c *Controller) Create(ctx context.Context, input *CreateInput) (groupResponse, error) {
	workspaceID, err := workspacehttp.Scope(ctx)
	if err != nil {
		return nil, err
	}
	dto, err := input.Decode()
	if err != nil || dto == nil {
		return nil, badRequest("Invalid request body")
	}
	if err := valid(dto, &dto.Name); err != nil {
		return nil, err
	}
	group, err := c.service.Create(ctx, workspaceID, dto)
	if err != nil {
		return nil, c.fail("create", err)
	}
	return reply(http.StatusCreated, "Monitor group created successfully", group)
}

func (c *Controller) FindByID(ctx context.Context, input *FindByIDInput) (groupResponse, error) {
	workspaceID, err := workspacehttp.Scope(ctx)
	if err != nil {
		return nil, err
	}
	group, err := c.service.FindByID(ctx, workspaceID, input.Request.PathValue("id"))
	if err != nil {
		return nil, c.fail("fetch", err)
	}
	return reply(http.StatusOK, "success", group)
}

func (c *Controller) UpdatePartial(ctx context.Context, input *UpdatePartialInput) (groupResponse, error) {
	workspaceID, err := workspacehttp.Scope(ctx)
	if err != nil {
		return nil, err
	}
	dto, err := input.Decode()
	if err != nil {
		return nil, badRequest("Invalid request body")
	}
	if err := valid(&dto, dto.Name); err != nil {
		return nil, err
	}
	group, err := c.service.UpdatePartial(ctx, workspaceID, input.Request.PathValue("id"), &dto)
	if err != nil {
		return nil, c.fail("update", err)
	}
	return reply(http.StatusOK, "Monitor group updated successfully", group)
}

func (c *Controller) Delete(ctx context.Context, input *DeleteInput) (*httpx.Output[utils.ApiResponse[any]], error) {
	workspaceID, err := workspacehttp.Scope(ctx)
	if err != nil {
		return nil, err
	}
	if err := c.service.Delete(ctx, workspaceID, input.Request.PathValue("id")); err != nil {
		return nil, c.fail("delete", err)
	}
	return httpx.Reply(http.StatusOK, utils.NewSuccessResponse[any]("Monitor group deleted successfully", nil))
}

func (c *Controller) Pause(ctx context.Context, input *PauseInput) (groupResponse, error) {
	return c.setActive(ctx, input.Request.PathValue("id"), false, "Monitor group paused successfully")
}

func (c *Controller) Resume(ctx context.Context, input *ResumeInput) (groupResponse, error) {
	return c.setActive(ctx, input.Request.PathValue("id"), true, "Monitor group resumed successfully")
}

func (c *Controller) setActive(ctx context.Context, id string, active bool, message string) (groupResponse, error) {
	workspaceID, err := workspacehttp.Scope(ctx)
	if err != nil {
		return nil, err
	}
	group, err := c.service.SetActive(ctx, workspaceID, id, active)
	if err != nil {
		return nil, c.fail("pause or resume", err)
	}
	return reply(http.StatusOK, message, group)
}

func (c *Controller) Move(ctx context.Context, input *MoveInput) (groupResponse, error) {
	workspaceID, err := workspacehttp.Scope(ctx)
	if err != nil {
		return nil, err
	}
	dto, err := input.Decode()
	if err != nil {
		return nil, badRequest("Invalid request body")
	}
	if err := valid(&dto, nil); err != nil {
		return nil, err
	}
	group, err := c.service.Move(ctx, workspaceID, input.Request.PathValue("id"), &dto)
	if err != nil {
		return nil, c.fail("move", err)
	}
	return reply(http.StatusOK, "Monitor group moved successfully", group)
}

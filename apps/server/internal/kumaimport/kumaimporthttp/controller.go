// Package kumaimporthttp is the API of the import from Uptime Kuma (PP-39): an owner uploads the
// kuma.db file, once for a preview and once more to import it. The server keeps nothing in between.
package kumaimporthttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"peekaping/internal/httpx"
	"peekaping/internal/kumaimport"
	"peekaping/internal/modules/workspace"
	"peekaping/internal/modules/workspace/workspacehttp"
	"peekaping/internal/modules/workspaceport"
	"peekaping/internal/utils"

	"go.uber.org/zap"
)

// busyRetry is how long a client is asked to wait while another file is being read
const busyRetry = 10 * time.Second

type params struct {
	Preview  bool   `query:"preview" doc:"true to answer what the import would do, and change nothing"`
	Replaces string `query:"replaces" doc:"The replaces of the preview that the user agreed to, for the import after it. If the import would now replace the workspace's settings differently, it is refused with 409 (KUMA_SETTINGS_CHANGED). Without it nothing is compared."`
}

type importInput = httpx.Input[httpx.BinaryBody, params]

// Report is what an import did, or in a preview would do
type Report struct {
	Preview bool                  `json:"preview" doc:"Whether this is a preview, which changed nothing"`
	Created workspaceport.Created `json:"created"`
	// Records is set in a preview
	Records *workspaceport.PlannedRecords `json:"records,omitempty" doc:"The records the import would make, in a preview only"`
	// Replaces is set in a preview
	Replaces *string                `json:"replaces,omitempty" doc:"The settings of the workspace that the import would replace, as one text, in a preview only. Send it back as it is when you import."`
	Changes  []workspaceport.Change `json:"changes" doc:"Everything that comes over differently from how Uptime Kuma has it, or doesn't come over"`
}

// fileErrors are the refusals of a file as a whole, with the code and the message of each
var fileErrors = []struct {
	err           error
	code, message string
}{
	{kumaimport.ErrNotKuma, "NOT_KUMA_DATABASE", "This file is not an Uptime Kuma database"},
	{kumaimport.ErrDamaged, "KUMA_DATABASE_DAMAGED", "This Uptime Kuma database is damaged"},
	{kumaimport.ErrOldVersion, "KUMA_VERSION_NOT_SUPPORTED", "This database is from Uptime Kuma 1.x. Upgrade Uptime Kuma to 2.x first"},
	{kumaimport.ErrTooLarge, "KUMA_SETUP_TOO_LARGE", "The setup in this Uptime Kuma database is too large to import"},
}

type Controller struct {
	service workspaceport.Service
	logger  *zap.SugaredLogger
	// busy is held while a file is received and read: one at a time in this process, so that uploads
	// can't fill its disk
	busy sync.Mutex
}

func NewController(service workspaceport.Service, logger *zap.SugaredLogger) *Controller {
	c := &Controller{service: service, logger: logger.Named("[kumaimport-controller]")}
	if err := removeStale(time.Now()); err != nil {
		c.logger.Errorw("An Uptime Kuma file of an earlier upload was not deleted", "error", err)
	}
	return c
}

// Import answers POST workspace/import/kuma. The role is checked before the body is read, so that a
// caller who may not import can't make the server store a file.
func (c *Controller) Import(ctx context.Context, input *importInput) (*httpx.Output[Report], error) {
	if err := workspace.RequireRole(ctx, workspace.RoleOwner); err != nil {
		return nil, c.fail(err)
	}
	preview, err := utils.GetQueryBool(input.Request, "preview")
	if err != nil {
		return nil, httpx.Fail(http.StatusBadRequest, httpx.ErrorBody{Message: "preview must be true or false"})
	}
	if !c.busy.TryLock() {
		return nil, httpx.TooManyRequests("Another Uptime Kuma file is being read. Try again in a moment", busyRetry)
	}
	defer c.busy.Unlock()

	kuma, err := c.read(ctx, input.Request)
	if err != nil {
		return nil, c.fail(err)
	}
	report, err := c.run(ctx, kuma.Document, preview != nil && *preview, seen(input.Request))
	if err != nil {
		return nil, c.fail(err)
	}
	report.Changes = slices.Concat([]workspaceport.Change{}, kuma.Notes, report.Changes)
	return httpx.Reply(http.StatusOK, *report)
}

// seen is what the caller says the preview replaced, and nil if it says nothing
func seen(r *http.Request) *string {
	query := r.URL.Query()
	if !query.Has("replaces") {
		return nil
	}
	replaces := query.Get("replaces")
	return &replaces
}

// read receives the file and reads it. The file is gone when it returns.
func (c *Controller) read(ctx context.Context, r *http.Request) (*kumaimport.Result, error) {
	if err := removeStale(time.Now()); err != nil {
		c.logger.Errorw("An Uptime Kuma file of an earlier upload was not deleted", "error", err)
	}
	file, err := receive(r.Body)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := file.remove(); err != nil {
			c.logger.Errorw("An uploaded Uptime Kuma file was not deleted", "path", file.path, "error", err)
		}
	}()
	return kumaimport.Convert(ctx, file.path, c.service.Check)
}

func (c *Controller) run(ctx context.Context, doc *workspaceport.Document, preview bool, seen *string) (*Report, error) {
	if preview {
		planned, err := c.service.Preview(ctx, doc)
		if err != nil {
			return nil, err
		}
		return &Report{Preview: true, Created: planned.Created, Records: &planned.Records, Replaces: &planned.Replaces, Changes: append(planned.ReplacedSettings, planned.Changes...)}, nil
	}
	userID, _ := httpx.Value(ctx, "userId").(string)
	result, err := c.service.Import(ctx, userID, doc, seen)
	if err != nil {
		return nil, err
	}
	return &Report{Created: result.Created, Changes: append(result.ReplacedSettings, result.Changes...)}, nil
}

// fail turns an error into its answer: a 400 for the file, the answer an error already is, and 500
// for a failure of the server
func (c *Controller) fail(err error) error {
	for _, refusal := range fileErrors {
		if errors.Is(err, refusal.err) {
			return rejected(refusal.code, refusal.message, []workspaceport.Problem{{Record: workspaceport.RecordFile, Message: refusal.message}})
		}
	}
	var invalid *workspaceport.InvalidFileError
	if errors.As(err, &invalid) {
		return rejected("INVALID_WORKSPACE_FILE", fmt.Sprintf("The file can't be imported: %d problem(s)", len(invalid.Problems)), invalid.Problems)
	}
	if errors.Is(err, workspaceport.ErrSettingsChanged) {
		message := "The settings of this workspace have changed since the preview. Look at a new preview first"
		return httpx.Fail(http.StatusConflict, workspaceport.ImportRejectedResponse{
			Message: message, Error: workspaceport.ImportRejected{Code: "KUMA_SETTINGS_CHANGED", Problems: []workspaceport.Problem{}},
		})
	}
	var answer *httpx.ResponseError
	if errors.As(err, &answer) {
		return answer
	}
	if answer := workspacehttp.Fail(err); answer != nil {
		return answer
	}
	c.logger.Errorw("An import from Uptime Kuma failed", "error", err)
	return httpx.Fail(http.StatusInternalServerError, utils.NewFailResponse("Internal server error"))
}

func rejected(code, message string, found []workspaceport.Problem) error {
	return httpx.Fail(http.StatusBadRequest, workspaceport.ImportRejectedResponse{
		Message: message, Error: workspaceport.ImportRejected{Code: code, Problems: found},
	})
}

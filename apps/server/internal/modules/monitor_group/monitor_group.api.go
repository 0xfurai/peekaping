package monitor_group

import (
	"peekaping/internal/httpx"
)

type FindAllInput = httpx.Input[httpx.NoBody, struct{}]

type CreateParams struct {
}
type CreateInput = httpx.Input[*CreateDto, CreateParams]

type IDParams struct {
	Id string `path:"id" doc:"Monitor group ID" required:"true"`
}
type FindByIDInput = httpx.Input[httpx.NoBody, IDParams]
type UpdatePartialInput = httpx.Input[PartialUpdateDto, IDParams]
type DeleteInput = httpx.Input[httpx.NoBody, IDParams]
type PauseInput = httpx.Input[httpx.NoBody, IDParams]
type ResumeInput = httpx.Input[httpx.NoBody, IDParams]
type MoveInput = httpx.Input[MoveDto, IDParams]

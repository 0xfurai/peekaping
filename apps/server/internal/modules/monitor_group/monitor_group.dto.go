package monitor_group

type CreateDto struct {
	Name     string  `json:"name" validate:"required,min=1,max=150" doc:"1 to 150 characters, not blank" example:"Production"`
	ParentID *string `json:"parent_id,omitempty" doc:"The group to put the new one in. Omitted or empty is the top level."`
}

type PartialUpdateDto struct {
	Name     *string `json:"name,omitempty" validate:"omitempty,min=1,max=150" doc:"1 to 150 characters, not blank" example:"Production"`
	ParentID *string `json:"parent_id,omitempty" doc:"The group to move this one into; empty is the top level. Omitted, the group stays where it is."`
}

type MoveDto struct {
	ParentID *string `json:"parent_id" validate:"required" nullable:"false" doc:"The group to put this one in, empty for the top level"`
	BeforeID string  `json:"before_id,omitempty" doc:"Put the group directly before this one, a group of the same parent. Without before_id and after_id it goes first."`
	AfterID  string  `json:"after_id,omitempty" doc:"Put the group directly after this one, a group of the same parent"`
}

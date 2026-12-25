package monitor_group

type CreateDto struct {
	Name     string  `json:"name" validate:"required,min=1,max=150" doc:"1 to 150 characters, not blank" example:"Production"`
	ParentID *string `json:"parent_id,omitempty" doc:"The group to put the new one in. Omitted or empty is the top level."`
}

type PartialUpdateDto struct {
	Name     *string `json:"name,omitempty" validate:"omitempty,min=1,max=150" doc:"1 to 150 characters, not blank" example:"Production"`
	ParentID *string `json:"parent_id,omitempty" doc:"The group to move this one into; empty is the top level. Omitted, the group stays where it is."`
}

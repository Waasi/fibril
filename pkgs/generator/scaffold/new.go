package scaffold

import (
	"github.com/waasi/fibril/pkgs/generator/schema"
	"github.com/waasi/fibril/pkgs/models"
	"github.com/waasi/fibril/pkgs/utils/inflect"
)

func NewCrud(module string, model schema.Model, formats []models.Format, references []Reference) (Crud, error) {
	resource, err := models.ParseModelResource(inflect.Snake(model.Name))
	if err != nil {
		return Crud{}, err
	}
	crud := Crud{Module: module, Model: model, Resource: resource, Formats: formats, References: references}
	for name, action := range map[string]*models.Action{
		"list_" + resource.Collection(): &crud.List,
		"get_" + resource.Name():        &crud.Show,
		"new_" + resource.Name():        &crud.New,
		"create_" + resource.Name():     &crud.Create,
		"edit_" + resource.Name():       &crud.Edit,
		"update_" + resource.Name():     &crud.Update,
		"delete_" + resource.Name():     &crud.Delete,

		"create_" + resource.Name() + "_upload": &crud.Upload,
	} {
		if *action, err = models.ParseAction(resource, name); err != nil {
			return Crud{}, err
		}
	}
	return crud, nil
}

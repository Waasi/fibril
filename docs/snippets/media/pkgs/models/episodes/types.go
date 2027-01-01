package episodes

import "github.com/waasi/fibril/pkgs/data"

type Episode struct {
	data.Record `bson:",inline"`
	Title       string      `json:"title" bson:"title" validate:"required"`
	Cover       *data.File  `json:"cover" bson:"cover,omitempty" file:"image"`
	Audio       data.File   `json:"audio" bson:"audio" file:"audio" validate:"required"`
	Clips       []data.File `json:"clips" bson:"clips,omitempty" file:"video"`
}

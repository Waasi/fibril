package scaffold

import (
	"bytes"
	"slices"

	"github.com/waasi/fibril/pkgs/models"
)

func (project Project) InstructionFiles() ([]models.File, error) {
	files, err := render("templates/instructions", project.values())
	if err != nil {
		return nil, err
	}
	skill := slices.IndexFunc(files, func(file models.File) bool { return file.Path == SkillPath })
	return append(files, models.File{Path: ClaudeSkillPath, Content: files[skill].Content}), nil
}

func (project Project) HasWritten(guide []byte) (bool, error) {
	everyFormat := []models.Format{models.HTML, models.JSON, models.XML}
	for selected := 1; selected < 1<<len(everyFormat); selected++ {
		project.Formats = nil
		for index, format := range everyFormat {
			if selected&(1<<index) != 0 {
				project.Formats = append(project.Formats, format)
			}
		}
		for _, project.Compose = range []bool{false, true} {
			files, err := render("templates/earlier", project.values())
			if err != nil {
				return false, err
			}
			if slices.ContainsFunc(files, func(file models.File) bool { return file.Path == ClaudePath && bytes.Equal(file.Content, guide) }) {
				return true, nil
			}
		}
	}
	return false, nil
}

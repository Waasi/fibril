package main

import (
	"bytes"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/generator/lockfile"
	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/models"
)

type instructionPlan struct {
	files []models.File
	steps []string
}

func addInstructions(command *cobra.Command, isDryRun bool) error {
	found, err := project.Find(".")
	if err != nil {
		return err
	}
	lock, err := lockfile.Read(found.Root)
	if err != nil {
		return err
	}
	plan, err := planInstructions(found, lock)
	if err != nil {
		return err
	}
	report, err := engine.Write(found.Root, plan.files, engine.Options{DryRun: isDryRun})
	if err != nil {
		return err
	}
	if len(plan.files) > 0 {
		printLine(command, "\nInstructions for coding agents:")
		printPaths(command, report)
	}
	for _, step := range plan.steps {
		printLine(command, "\n"+step)
	}
	if isDryRun || len(plan.files) == 0 {
		return nil
	}
	lock.Record(plan.files, report.Created)
	return lock.Save(found.Root)
}

func planInstructions(found project.Project, lock lockfile.Lock) (instructionPlan, error) {
	described := scaffold.Project{
		Name:     filepath.Base(found.Root),
		Module:   found.Module,
		Formats:  found.Config.Formats,
		Database: found.Config.Database,
		Compose:  isFile(found.Root, "compose.yaml"),
	}
	files, err := described.InstructionFiles()
	if err != nil {
		return instructionPlan{}, err
	}
	generated, current := map[string][]byte{}, map[string][]byte{}
	for _, file := range files {
		generated[file.Path] = file.Content
		if current[file.Path], err = readProjectFile(found.Root, file.Path); err != nil {
			return instructionPlan{}, err
		}
	}
	var plan instructionPlan
	isMissing := func(path string) bool { return current[path] == nil && !lock.Has(path) }
	isAddingGuide := isMissing(scaffold.GuidePath)
	if isAddingGuide {
		plan.files = append(plan.files, models.File{Path: scaffold.GuidePath, Content: generated[scaffold.GuidePath]})
	}
	if isAddingGuide || bytes.Equal(current[scaffold.GuidePath], generated[scaffold.GuidePath]) {
		if err := plan.pointToGuide(found.Root, described, current[scaffold.ClaudePath], generated[scaffold.ClaudePath], isAddingGuide); err != nil {
			return instructionPlan{}, err
		}
	}
	shared, copied := current[scaffold.SkillPath], current[scaffold.ClaudeSkillPath]
	switch {
	case isMissing(scaffold.SkillPath):
		content := generated[scaffold.SkillPath]
		if copied != nil {
			content = copied
		}
		plan.files = append(plan.files, models.File{Path: scaffold.SkillPath, Content: content})
	case shared != nil && copied != nil && !bytes.Equal(shared, copied):
		plan.steps = append(plan.steps, describeSkills(lock.IsPristine(scaffold.SkillPath, shared), lock.IsPristine(scaffold.ClaudeSkillPath, copied)))
	}
	return plan, nil
}

func (plan *instructionPlan) pointToGuide(root string, described scaffold.Project, current, pointer []byte, isAddingGuide bool) error {
	claude := filepath.Join(root, scaffold.ClaudePath)
	if current == nil || bytes.Contains(current, []byte(scaffold.GuideImport)) || isSameFile(claude, filepath.Join(root, scaffold.GuidePath)) {
		return nil
	}
	isGenerated, err := described.HasWritten(current)
	if err != nil {
		return err
	}
	switch {
	case isGenerated && !isLink(claude):
		plan.files = append(plan.files, models.File{Path: scaffold.ClaudePath, Content: pointer, Update: true})
	case isAddingGuide:
		plan.steps = append(plan.steps, "The instructions are now in "+scaffold.GuidePath+", which many coding agents read. "+scaffold.ClaudePath+" isn't the file that this fibril writes, so it was kept. Move what you added there to "+scaffold.GuidePath+", then replace all of its text with this line, so that Claude Code reads the same instructions:\n  "+scaffold.GuideImport)
	}
	return nil
}

func isSameFile(first, second string) bool {
	one, err := os.Stat(first)
	if err != nil {
		return false
	}
	other, err := os.Stat(second)
	return err == nil && os.SameFile(one, other)
}

func isLink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

func describeSkills(isSharedPristine, isCopyPristine bool) string {
	edited, other := scaffold.SkillPath, scaffold.ClaudeSkillPath
	if isSharedPristine == isCopyPristine {
		return edited + " and " + other + " differ, so agents read different instructions. Copy the one you want to keep over the other."
	}
	if isSharedPristine {
		edited, other = other, edited
	}
	return "You changed " + edited + ", but not its copy " + other + ". Copy your change, so that every agent reads the same."
}

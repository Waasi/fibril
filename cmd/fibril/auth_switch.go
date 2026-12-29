package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/waasi/fibril/pkgs/generator/engine"
	"github.com/waasi/fibril/pkgs/generator/lockfile"
	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/roots"
	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/generator/schema"
	"github.com/waasi/fibril/pkgs/generator/wiring"
	"github.com/waasi/fibril/pkgs/models"
)

type providerSwitch struct {
	from    string
	parts   authParts
	old     []models.File
	wanted  []models.File
	removed []string
	unused  []string
}

func (change providerSwitch) isWanted(name string) bool {
	return contentIn(change.wanted, name) != nil
}

func (change providerSwitch) isOld(name string) bool {
	return contentIn(change.old, name) != nil
}

func contentIn(files []models.File, name string) []byte {
	index := slices.IndexFunc(files, func(file models.File) bool { return file.Path == name })
	if index < 0 {
		return nil
	}
	return files[index].Content
}

func (plan *authPlan) isSwitch() bool {
	return plan.change.from != ""
}

func (plan *authPlan) prepareSwitch(found project.Project) error {
	var err error
	if plan.change.old, err = plan.change.parts.files(found.Module, plan.change.from); err != nil {
		return err
	}
	if plan.change.wanted, err = plan.parts.files(found.Module, plan.provider); err != nil {
		return err
	}
	return plan.checkNewNames(found.Root)
}

func (plan *authPlan) checkNewNames(root string) error {
	change := plan.change
	for _, folder := range authFolders[plan.provider] {
		if slices.ContainsFunc(change.old, func(file models.File) bool { return path.Dir(file.Path) == folder }) {
			continue
		}
		sources, err := readPackage(root, folder)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(sources, func(source models.File) bool { return !change.isWanted(source.Path) }) {
			return nameIsTaken(folder)
		}
	}
	for file, names := range authNames[plan.provider] {
		if !change.isWanted(file) {
			continue
		}
		known, err := declaredBesides(root, path.Dir(file), func(name string) bool { return change.isOld(name) || change.isWanted(name) })
		if err != nil {
			return err
		}
		for _, name := range names {
			if slices.Contains(known, name) {
				return declarationIsTaken(path.Dir(file), name)
			}
		}
	}
	return nil
}

func (plan *authPlan) replaceProvider(root string) error {
	change := &plan.change
	for _, file := range change.wanted {
		current, err := readProjectFile(root, file.Path)
		if err != nil {
			return err
		}
		old := contentIn(change.old, file.Path)
		switch {
		case current == nil:
			plan.files = append(plan.files, file)
		case file.Path == accountFile:
			plan.extendAccount(current, old, file.Content)
		case bytes.Equal(current, file.Content) || bytes.Equal(old, file.Content):
		case old == nil:
			return nameIsTaken(file.Path)
		default:
			if !bytes.Equal(current, old) {
				plan.outdated = append(plan.outdated, file.Path)
			}
			file.Update = true
			plan.files = append(plan.files, file)
		}
	}
	for _, file := range change.old {
		if change.isWanted(file.Path) {
			continue
		}
		current, err := readProjectFile(root, file.Path)
		if err != nil {
			return err
		}
		if current != nil {
			change.removed = append(change.removed, file.Path)
		}
		if current != nil && !bytes.Equal(current, file.Content) {
			plan.outdated = append(plan.outdated, file.Path)
		}
		if page, isPage := strings.CutSuffix(file.Path, ".templ"); isPage && isFile(root, page+"_templ.go") {
			change.removed = append(change.removed, page+"_templ.go")
		}
	}
	return nil
}

func (plan *authPlan) extendAccount(current, old, wanted []byte) {
	methods, isLonger := bytes.CutPrefix(wanted, old)
	if !isLonger || bytes.Contains(current, []byte(") SetClerkUser(")) {
		return
	}
	plan.files = append(plan.files, models.File{Path: accountFile, Content: slices.Concat(current, methods), Update: true})
}

func (plan *authPlan) switchUser(found project.Project) error {
	sources, err := readPackage(found.Root, "pkgs/models/users")
	if err != nil {
		return err
	}
	fields, err := userFields(sources)
	if err != nil {
		return err
	}
	if plan.provider == passwordProvider {
		if slices.ContainsFunc(fields, func(field wiring.Field) bool { return field.Name == "ClerkID" && isRequired(field) }) {
			return errors.New("people who sign up with a password have no Clerk ID, but the User model requires one. Change the field in pkgs/models/users, then run the command again:\n  " + clerkIDDeclaration)
		}
		return checkPasswordUser(fields)
	}
	old, err := userModelFiles(found.Module, passwordProvider)
	if err != nil {
		return err
	}
	wanted, err := userModelFiles(found.Module, clerkProvider)
	if err != nil {
		return err
	}
	isGenerated := bytes.Equal(contentIn(sources, userTypesFile), contentIn(old, userTypesFile))
	if !isGenerated {
		if err := checkClerkUser(fields); err != nil {
			return err
		}
		wanted = slices.DeleteFunc(wanted, func(file models.File) bool { return file.Path != userStoreFile })
	}
	for _, file := range wanted {
		current, err := readProjectFile(found.Root, file.Path)
		if err != nil {
			return err
		}
		known := contentIn(old, file.Path)
		switch {
		case current == nil || bytes.Equal(current, file.Content) || bytes.Equal(known, file.Content):
		case bytes.Equal(current, known) || file.Path != userStoreFile:
			if !bytes.Equal(current, known) {
				plan.outdated = append(plan.outdated, file.Path)
			}
			file.Update = true
			plan.files = append(plan.files, file)
		}
	}
	return plan.checkStoreIndexes(found.Root)
}

func userModelFiles(module, provider string) ([]models.File, error) {
	model, err := schema.NewUserModel(provider == clerkProvider)
	if err != nil {
		return nil, err
	}
	return scaffold.Model{Model: model, Module: module}.Files()
}

func (plan *authPlan) checkStoreIndexes(root string) error {
	stores, err := readPackage(root, "pkgs/mongo")
	if err != nil {
		return err
	}
	for _, store := range stores {
		if planned := contentIn(plan.files, store.Path); planned != nil {
			store.Content = planned
		}
		if usersCollection.Match(store.Content) && uniqueEmail.Match(store.Content) {
			return errors.New("Clerk can move an email from one user to another, so it can't be unique anymore. In " + store.Path + ", replace\n  EnsureUniqueIndexes(ctx, \"email\")\nwith\n  EnsureUniqueIndexes(ctx, \"clerkId\")\nthen run the command again")
		}
	}
	return nil
}

func (plan *authPlan) finishSwitch(found project.Project) error {
	if plan.provider == passwordProvider {
		if err := plan.disconnectClerkPages(found.Root); err != nil {
			return err
		}
	}
	if err := plan.checkUses(found); err != nil {
		return err
	}
	if err := plan.addSwitchMigration(found.Root); err != nil {
		return err
	}
	if err := plan.replacePublicWrites(found.Root); err != nil {
		return err
	}
	return plan.removeSettings(found.Root)
}

func (plan *authPlan) disconnectClerkPages(root string) error {
	components, err := readPackage(root, "views/components")
	if err != nil {
		return err
	}
	for _, component := range components {
		if planned := contentIn(plan.files, component.Path); planned != nil {
			component.Content = planned
		}
		if plan.change.isOld(component.Path) || !bytes.Contains(component.Content, []byte(clerkComponent)) {
			continue
		}
		content := clerkLine.ReplaceAll(component.Content, nil)
		if bytes.Contains(content, []byte(clerkComponent)) {
			return errors.New(component.Path + " uses " + clerkComponent + ", which goes away: remove it, then run the command again")
		}
		plan.replace(models.File{Path: component.Path, Content: content, Update: true})
	}
	return nil
}

func (plan *authPlan) addSwitchMigration(root string) error {
	existing, err := roots.Migrations(root)
	if err != nil {
		return err
	}
	base := "switch_to_" + plan.provider
	if len(existing) > 0 {
		latest := slices.MaxFunc(existing, func(a, b models.Migration) int { return int(a.Version - b.Version) })
		if latest.Name == base || strings.HasPrefix(latest.Name, base+"_") {
			return nil
		}
	}
	name := base
	for number := 2; slices.ContainsFunc(existing, func(migration models.Migration) bool { return migration.Name == name }); number++ {
		name = base + "_" + strconv.Itoa(number)
	}
	migration, err := models.ParseMigration(name, existing, time.Now())
	if err != nil {
		return err
	}
	stores, err := readPackage(root, "pkgs/mongo")
	if err != nil {
		return err
	}
	collection := "users"
	for _, store := range stores {
		if match := usersCollection.FindSubmatch(store.Content); match != nil {
			collection = string(match[1])
		}
	}
	files, err := scaffold.AuthSwitch{Migration: migration, Collection: collection, ToClerk: plan.provider == clerkProvider}.Files()
	plan.files = append(plan.files, files...)
	return err
}

func (plan *authPlan) replacePublicWrites(root string) error {
	config, err := readProjectFile(root, project.ConfigFilename)
	if err != nil {
		return err
	}
	removed, added := scaffold.PublicWrites(contentIn(plan.change.old, signInRoutesFile)), scaffold.PublicWrites(contentIn(plan.change.wanted, signInRoutesFile))
	updated, err := project.ReplacePublicWrites(config, removed, added)
	if err != nil || bytes.Equal(updated, config) {
		return err
	}
	plan.replace(models.File{Path: project.ConfigFilename, Content: updated, Update: true})
	return nil
}

func (plan *authPlan) removeSettings(root string) error {
	remaining, err := plan.remainingFiles(root)
	if err != nil {
		return err
	}
	kept := plan.parts.settings(plan.provider, "")
	var unused []string
	for _, setting := range plan.change.parts.settings(plan.change.from, "") {
		name := settingName(setting)
		if slices.ContainsFunc(kept, func(other string) bool { return settingName(other) == name }) {
			continue
		}
		if !mentions(remaining, name) {
			unused = append(unused, setting)
			plan.change.unused = append(plan.change.unused, name)
		}
	}
	example, err := plan.contentOf(root, exampleSettings)
	if err != nil || example == nil {
		return err
	}
	lines := slices.DeleteFunc(strings.SplitAfter(string(example), "\n"), func(line string) bool {
		return slices.Contains(unused, strings.TrimSpace(line))
	})
	if updated := strings.Join(lines, ""); updated != string(example) {
		plan.replace(models.File{Path: exampleSettings, Content: []byte(updated), Update: true})
	}
	return nil
}

func settingName(setting string) string {
	name, _, _ := strings.Cut(setting, "=")
	return name
}

func writeSwitch(command *cobra.Command, root string, plan authPlan, options engine.Options) (models.Report, error) {
	lock, err := lockfile.Read(root)
	if err != nil {
		return models.Report{}, err
	}
	generated := append(pristineUpdates(root, plan.files, lock), plan.outdated...)
	isLast := func(file models.File) bool { return file.Path == signInTypesFile }
	report, err := engine.Write(root, slices.DeleteFunc(slices.Clone(plan.files), isLast), options)
	report.Deleted = plan.change.removed
	if err != nil {
		return report, err
	}
	if !options.DryRun {
		if err := deleteFiles(root, plan.change.removed); err != nil {
			return report, err
		}
	}
	types, err := engine.Write(root, slices.DeleteFunc(slices.Clone(plan.files), func(file models.File) bool { return !isLast(file) }), options)
	report.Created, report.Updated = append(report.Created, types.Created...), append(report.Updated, types.Updated...)
	if err != nil || options.DryRun {
		return report, err
	}
	lock.Forget(plan.change.removed)
	lock.Record(plan.files, append(generated, report.Created...))
	if err := lock.Save(root); err != nil {
		return report, err
	}
	return report, regenerate(command, root)
}

func deleteFiles(root string, names []string) error {
	for _, name := range names {
		target := filepath.Join(root, filepath.FromSlash(name))
		if err := os.Remove(target); err != nil {
			return err
		}
		folder := filepath.Dir(target)
		entries, err := os.ReadDir(folder)
		if err != nil {
			return err
		}
		if len(entries) == 0 {
			if err := os.Remove(folder); err != nil {
				return err
			}
		}
	}
	return nil
}

func (plan *authPlan) explainSwitch(command *cobra.Command) {
	printLine(command, switchNotes[plan.provider])
	if len(plan.change.unused) > 0 {
		printLine(command, "\nNothing reads these settings anymore. Remove them from .env and from production once you're sure that you won't switch back:\n  "+strings.Join(plan.change.unused, ", "))
	}
}

func nameIsTaken(name string) error {
	return fmt.Errorf("%s already exists, and fibril g auth needs that name: rename it first", name)
}

func declarationIsTaken(folder, name string) error {
	return fmt.Errorf("%s already declares %s, and fibril g auth needs that name: rename it first", folder, name)
}

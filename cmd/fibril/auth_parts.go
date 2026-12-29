package main

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/generator/scaffold"
	"github.com/waasi/fibril/pkgs/generator/wiring"
	"github.com/waasi/fibril/pkgs/models"
)

type authParts struct {
	HTML      bool
	JSON      bool
	HTMLEmail bool
}

func (plan *authPlan) chooseParts(found project.Project) error {
	wanted := authParts{HTML: slices.Contains(found.Config.Formats, models.HTML), JSON: slices.Contains(found.Config.Formats, models.JSON), HTMLEmail: hasTempl(found)}
	if plan.isInstalled {
		installed, err := installedParts(found.Root, wanted)
		if err != nil {
			return err
		}
		plan.installed = installed
		wanted = authParts{HTML: wanted.HTML || installed.HTML, JSON: wanted.JSON || installed.JSON, HTMLEmail: wanted.HTMLEmail || installed.HTMLEmail}
	}
	plan.parts, plan.change.parts = wanted, plan.installed
	if plan.provider == clerkProvider {
		plan.installed, plan.parts = authParts{HTML: plan.installed.HTML}, authParts{HTML: wanted.HTML}
	}
	switch {
	case wanted.HTML && !wanted.HTMLEmail:
		return errors.New("fibril g auth writes pages, because fibril.json has html in its formats, but this project doesn't have templ: add it with go get -tool github.com/a-h/templ/cmd/templ")
	case !wanted.HTML && !wanted.JSON:
		return errors.New("fibril g auth writes pages or JSON endpoints, so it needs html or json in the formats of fibril.json")
	}
	return nil
}

func installedParts(root string, unknown authParts) (authParts, error) {
	installed := unknown
	for _, part := range []struct {
		folder, structure, field string
		isInstalled              *bool
	}{
		{"handlers/authentication", "AuthenticationHandler", "ShowSignIn", &installed.HTML},
		{"types", authDependency.Type, "Tokens", &installed.JSON},
	} {
		sources, err := readPackage(root, part.folder)
		if err != nil {
			return authParts{}, err
		}
		for _, source := range sources {
			fields, err := wiring.Fields(source.Content, part.structure)
			if errors.Is(err, wiring.ErrUnexpectedShape) {
				continue
			}
			if err != nil {
				return authParts{}, fmt.Errorf("%s: %w", source.Path, err)
			}
			*part.isInstalled = slices.ContainsFunc(fields, func(field wiring.Field) bool { return field.Name == part.field })
		}
	}
	installed.HTMLEmail = installed.HTML || isFile(root, emailPage)
	return installed, nil
}

func checkSignInPage(found project.Project, formats []models.Format) error {
	if !slices.Contains(formats, models.HTML) {
		return nil
	}
	installed, err := installedParts(found.Root, authParts{HTML: true})
	if err != nil || installed.HTML {
		return err
	}
	provider, err := installedProvider(found.Root)
	if err != nil {
		return err
	}
	step := "run"
	if !slices.Contains(found.Config.Formats, models.HTML) {
		step = "add html to the formats in fibril.json, run"
	}
	return fmt.Errorf("new pages send signed-out visitors to /sign-in, which this project doesn't have yet, so nothing was written: %s fibril g auth --provider %s to add it, then this command again. Or pass --skip-tests, and choose in routes.go who may open them", step, provider)
}

func (parts authParts) files(module, provider string) ([]models.File, error) {
	if provider == clerkProvider {
		return scaffold.ClerkAuth{Module: module, HTML: parts.HTML}.Files()
	}
	return scaffold.Auth{Module: module, HTML: parts.HTML, JSON: parts.JSON, HTMLEmail: parts.HTMLEmail}.Files()
}

func (parts authParts) installedFiles(root, module, provider string) ([]models.File, error) {
	files, err := parts.files(module, provider)
	if err != nil || provider != passwordProvider {
		return files, err
	}
	older, err := scaffold.Auth{Module: module, HTML: parts.HTML, JSON: parts.JSON, HTMLEmail: parts.HTMLEmail, OnlyArgon2id: true}.Files()
	if err != nil {
		return nil, err
	}
	for index, file := range files {
		current, err := readProjectFile(root, file.Path)
		if err != nil {
			return nil, err
		}
		if old := contentIn(older, file.Path); current != nil && bytes.Equal(current, old) {
			files[index].Content = old
		}
	}
	return files, nil
}

func (parts authParts) settings(provider, tokenKey string) []string {
	settings := authSettings[provider]
	if !parts.HTML {
		settings = apiSettings[provider]
	}
	if provider == passwordProvider && parts.JSON {
		return slices.Concat(settings, []string{"TOKEN_KEY=" + tokenKey}, tokenSettings)
	}
	return settings
}

func (plan *authPlan) addsParts() bool {
	return plan.isInstalled && !plan.isSwitch() && plan.installed != plan.parts
}

func (plan *authPlan) reason() string {
	switch {
	case plan.isSwitch():
		return "switching to " + plan.provider + " replaces or deletes them"
	case plan.parts.HTML && !plan.installed.HTML:
		return "the pages need new versions of them"
	case plan.parts.JSON && !plan.installed.JSON:
		return "tokens for apps need new versions of them"
	}
	return "HTML emails need new versions of them"
}

func (plan *authPlan) compiled() string {
	switch {
	case plan.parts.HTML:
		return "views/authentication/html_templ.go"
	case plan.provider == passwordProvider && plan.parts.HTMLEmail:
		return strings.TrimSuffix(emailPage, ".templ") + "_templ.go"
	}
	return ""
}

func (plan *authPlan) checkNames(found project.Project) error {
	files, err := plan.parts.files(found.Module, plan.provider)
	if err != nil {
		return err
	}
	for _, folder := range authFolders[plan.provider] {
		isNeeded := slices.ContainsFunc(files, func(file models.File) bool { return path.Dir(file.Path) == folder })
		if isNeeded && isFolder(found.Root, folder) {
			return nameIsTaken(folder)
		}
	}
	for file, names := range authNames[plan.provider] {
		if !slices.ContainsFunc(files, func(other models.File) bool { return other.Path == file }) {
			continue
		}
		if isFile(found.Root, file) {
			return nameIsTaken(file)
		}
		known, err := declaredIn(found.Root, path.Dir(file))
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

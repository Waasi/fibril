package models

import (
	"fmt"
	"strings"

	"github.com/waasi/fibril/pkgs/utils/inflect"
)

func ParseResource(name string) (Resource, error) {
	resource := Resource{name: snake(name)}
	resource.collection = simplePlural(resource.name)
	if err := checkIdentifier("resource", resource.name); err != nil {
		return Resource{}, err
	}
	folder := resource.Package()
	if reservedResources[folder] || isPredeclared(folder) || checkIdentifier("resource", folder) != nil {
		return Resource{}, fmt.Errorf("%w: resource %q is reserved, choose another name", ErrInvalidName, name)
	}
	return resource, nil
}

func ParseModelResource(name string) (Resource, error) {
	resource, err := ParseResource(name)
	if err != nil {
		return Resource{}, err
	}
	if resource.Package() == sharedViews {
		return Resource{}, fmt.Errorf("%w: resource %q is reserved, views/%s holds the shared components", ErrInvalidName, name, sharedViews)
	}
	resource.collection = inflect.Plural(resource.name)
	return resource, nil
}

func (resource Resource) Name() string {
	return resource.name
}

func (resource Resource) Package() string {
	return strings.ReplaceAll(resource.name, "_", "")
}

func (resource Resource) Type() string {
	return pascal(resource.name)
}

func (resource Resource) Collection() string {
	return resource.collection
}

func (resource Resource) spellings() []string {
	return []string{resource.name, resource.Collection(), strings.TrimSuffix(resource.name, "s")}
}

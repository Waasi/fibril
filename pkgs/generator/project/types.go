package project

import "github.com/waasi/fibril/pkgs/models"

type Project struct {
	FibrilVersion string
	Root          string
	Module        string
	GoVersion     string
	Tools         []string
	Config        models.Config
}

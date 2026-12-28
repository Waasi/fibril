package models

const (
	HTML Format = "html"
	JSON Format = "json"
	XML  Format = "xml"

	NoDatabase Database = ""
	Mongo      Database = "mongo"

	versionLayout = "20060102150405"

	EmailFolder = "views/mailers"

	emailLayout    = "layout"
	compiledSuffix = "_templ"
	sharedViews    = "components"
)

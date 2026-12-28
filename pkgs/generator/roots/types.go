package roots

type kind struct {
	folder string
	suffix string
}

type member struct {
	Package string
	Field   string
	Type    string
}

type values struct {
	Module  string
	Members []member
}

package storage

func NewLinks(store Storage) Links {
	settings, err := ReadSettings()
	if err != nil {
		panic(err)
	}
	return Links{storage: store, settings: settings}
}

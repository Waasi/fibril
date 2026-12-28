package puremodels

const message = "Models are plain data and must not import a database driver or adapter. " +
	"Put queries in the adapter, such as pkgs/mongo, behind the Models interface in types/. " +
	"For ids and decimals, use data.ID and data.Decimal from github.com/waasi/fibril/pkgs/data."

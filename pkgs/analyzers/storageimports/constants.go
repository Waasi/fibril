package storageimports

const message = "Only cmd/ and pkgs/ may import a storage provider. " +
	"Take deps.Storage and use it with github.com/waasi/fibril/pkgs/storage/files, so STORAGE can switch providers without code changes."

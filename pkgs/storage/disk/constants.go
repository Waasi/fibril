package disk

const (
	partSize     = 2 << 20
	secretLength = 32
	secretFile   = "signing.key"
	folderMode   = 0o700
	fileMode     = 0o600

	detailsSuffix = ".json"
	partialSuffix = ".partial"
	partSuffix    = ".part."

	expiresParameter    = "expires"
	offsetParameter     = "offset"
	sizeParameter       = "size"
	typeParameter       = "type"
	signatureParameter  = "signature"
	uploadFolder        = "uploads"
	contentPolicy       = "default-src 'none'; sandbox"
	privateCacheControl = "private, max-age=3600"
)

package storageimports

import "golang.org/x/tools/go/analysis"

var Analyzer = &analysis.Analyzer{
	Name: "storageimports",
	Doc:  "enforces that handlers, middlewares, routers and views don't import storage providers",
	Run:  run,
}

var checkedFolders = map[string]bool{
	"handlers":    true,
	"middlewares": true,
	"routers":     true,
	"views":       true,
}

var providers = []string{
	"cloud.google.com/go/storage",
	"github.com/Azure/azure-sdk-for-go/sdk/storage",
	"github.com/aws/aws-sdk-go-v2/feature/s3",
	"github.com/aws/aws-sdk-go-v2/service/s3",
	"github.com/aws/aws-sdk-go/service/s3",
	"github.com/minio/minio-go",
	"github.com/waasi/fibril/pkgs/storage/disk",
	"github.com/waasi/fibril/pkgs/storage/gcs",
	"github.com/waasi/fibril/pkgs/storage/s3",
}

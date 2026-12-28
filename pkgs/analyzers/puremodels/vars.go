package puremodels

import "golang.org/x/tools/go/analysis"

var Analyzer = &analysis.Analyzer{
	Name: "puremodels",
	Doc:  "enforces that packages under pkgs/models don't import database drivers or adapters",
	Run:  run,
}

var databases = []string{
	"database/sql",
	"entgo.io/ent",
	"github.com/ClickHouse/clickhouse-go",
	"github.com/go-pg/pg",
	"github.com/go-sql-driver/mysql",
	"github.com/jackc/pgx",
	"github.com/jmoiron/sqlx",
	"github.com/lib/pq",
	"github.com/mattn/go-sqlite3",
	"github.com/redis/go-redis",
	"github.com/uptrace/bun",
	"github.com/waasi/fibril/pkgs/data/mongo",
	"github.com/waasi/gom",
	"go.etcd.io/bbolt",
	"go.mongodb.org/mongo-driver",
	"gorm.io",
	"modernc.org/sqlite",
}

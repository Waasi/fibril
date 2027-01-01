package scaffold

const (
	FiberVersion    = "v3.8.0"
	FiberCLIVersion = "v0.16.2"
	TemplVersion    = "v0.3.1118"
	GoVersion       = "1.27.5"
	MongoVersion    = "v2.11.0"

	PublicAccess = "conventions.Public"
	UserAccess   = "router.middlewares.Authentication.RequireUser"

	maximumDatabaseName = 50
	maximumColumns      = 5
	selectKind          = "Select"
	uploadViews         = "uploads.go"
	filesPath           = "github.com/waasi/fibril/pkgs/storage/files"
)

const (
	GuidePath       = "AGENTS.md"
	ClaudePath      = "CLAUDE.md"
	SkillPath       = ".agents/skills/fibril/SKILL.md"
	ClaudeSkillPath = ".claude/skills/fibril/SKILL.md"
	GuideImport     = "@" + GuidePath
)

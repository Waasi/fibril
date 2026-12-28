package inflect

var irregular = map[string]string{
	"ache": "aches", "alias": "aliases", "analysis": "analyses", "atlas": "atlases", "avalanche": "avalanches",
	"axis": "axes", "bias": "biases", "brownie": "brownies", "cache": "caches", "calorie": "calories",
	"calf": "calves", "canvas": "canvases", "child": "children", "cookie": "cookies", "crisis": "crises",
	"diagnosis": "diagnoses", "echo": "echoes", "elf": "elves", "emoji": "emojis", "emphasis": "emphases",
	"excuse": "excuses", "foot": "feet", "fuse": "fuses", "gas": "gases", "genie": "genies",
	"goose": "geese", "guru": "gurus", "half": "halves", "headache": "headaches", "hero": "heroes",
	"hoodie": "hoodies", "hypothesis": "hypotheses", "index": "indexes", "knife": "knives", "leaf": "leaves",
	"lens": "lenses", "life": "lives", "loaf": "loaves", "man": "men", "matrix": "matrices",
	"menu": "menus", "mouse": "mice", "movie": "movies", "muse": "muses", "niche": "niches",
	"ox": "oxen", "parenthesis": "parentheses", "person": "people", "potato": "potatoes", "quiz": "quizzes",
	"rookie": "rookies", "selfie": "selfies", "shelf": "shelves", "ski": "skis", "synthesis": "syntheses",
	"taxi": "taxis", "thesis": "theses", "thief": "thieves", "tomato": "tomatoes", "tooth": "teeth",
	"use": "uses", "vertex": "vertices", "veto": "vetoes", "wife": "wives", "wolf": "wolves",
	"woman": "women", "zombie": "zombies",
}

var uncountable = map[string]bool{
	"data": true, "equipment": true, "feedback": true, "fish": true, "info": true, "information": true,
	"media": true, "metadata": true, "news": true, "series": true, "sheep": true, "species": true,
}

var initialisms = map[string]bool{
	"acl": true, "api": true, "cdn": true, "cpu": true, "dns": true, "html": true, "http": true, "https": true,
	"gpu": true, "id": true, "ip": true, "json": true, "jwt": true, "kpi": true, "sku": true, "sms": true, "smtp": true, "sql": true, "ssh": true,
	"ssl": true, "tls": true, "ttl": true, "ui": true, "uri": true, "url": true, "uuid": true, "xml": true,
}

var singularOfIrregular = invert(irregular)

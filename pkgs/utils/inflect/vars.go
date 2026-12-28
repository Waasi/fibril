package inflect

var irregular = map[string]string{
	"child": "children", "foot": "feet", "goose": "geese", "half": "halves", "index": "indexes",
	"knife": "knives", "leaf": "leaves", "life": "lives", "man": "men", "matrix": "matrices",
	"mouse": "mice", "ox": "oxen", "person": "people", "quiz": "quizzes", "tooth": "teeth",
	"vertex": "vertices", "wife": "wives", "woman": "women",
}

var uncountable = map[string]bool{
	"data": true, "equipment": true, "feedback": true, "fish": true, "info": true, "information": true,
	"media": true, "metadata": true, "news": true, "series": true, "sheep": true, "species": true,
}

var initialisms = map[string]bool{
	"acl": true, "api": true, "cdn": true, "cpu": true, "dns": true, "html": true, "http": true, "https": true,
	"id": true, "ip": true, "json": true, "jwt": true, "sms": true, "smtp": true, "sql": true, "ssh": true,
	"ssl": true, "tls": true, "ttl": true, "ui": true, "uri": true, "url": true, "uuid": true, "xml": true,
}

var singularOfIrregular = invert(irregular)

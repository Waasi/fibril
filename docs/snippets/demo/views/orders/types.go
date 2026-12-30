package orders

type IndexData struct {
	Title string
}

type IndexResponse struct {
	Title string `json:"title"`
}

type ShowData struct {
	Title string
	ID    string
}

type ShowResponse struct {
	Title string `json:"title"`
	ID    string `json:"id"`
}

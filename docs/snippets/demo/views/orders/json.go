package orders

func IndexJSON(data IndexData) IndexResponse {
	return IndexResponse(data)
}

func ShowJSON(data ShowData) ShowResponse {
	return ShowResponse(data)
}

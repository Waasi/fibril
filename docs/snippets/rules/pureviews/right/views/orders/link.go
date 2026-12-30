package orders

func LinkTo(address, id string) string {
	return address + "/orders/" + id
}

package handlershape

import "go/types"

type shape struct {
	named  *types.Named
	fields *types.Struct
}

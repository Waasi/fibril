package schema

const (
	String Kind = iota
	Text
	Integer
	Float
	Number
	Boolean
	Time
	ID
	Map
	Any
	Ref
	Group
	Email
	File
)

const shellHint = ". If you wrote a {...} subdocument, quote the argument so the shell doesn't expand the braces, such as 'address:{city:string,zip:string}'"

package fixture

var raw = `a user
user of user
last user` + user // want "user"

// run `go test with no closing tick: this comment opens no string
var user int // want "user"

var u = "http://host" + `user
user`
var tail = user // want "user"

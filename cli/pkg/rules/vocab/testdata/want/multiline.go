package fixture

var raw = `a user
user of user
last user` // the user after the closing tick is scanned. want "user"

// run `go test with no closing tick: this comment opens no string
var user int // want "user"

var u = "http://host" + `user
user`
var tail = 1 // and so is this user. want "user"

package fixture

func pick(selector int) {
	switch selector { // the bare reserved word is never a Finding
	}
	// a switch in a comment is quiet too: the scanner cannot tell comments from code
	switch switchMode := selector; switchMode { // want "switch"
	}
}

var switch_mode int // want "switch"
var Switch int      // want "Switch"
var switches int    // want "switches"
var lambda int      // want "lambda"
var lambdas int     // want "lambdas"
var class int       // want "class"
// a class in a comment: Go does not reserve it, so it is flagged. want "class"
var _switch int // want "switch"

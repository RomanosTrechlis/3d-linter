package fixture

// A file that does not parse keeps every occurrence: a syntax error never hides one.
func broken( {
	_ = http.Client // want "Client"

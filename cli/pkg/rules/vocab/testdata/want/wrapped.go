package fixture

// A use Term wrapped across two comment lines: the comment marker is not a
// token, so the halves are adjacent. Canonical, no Finding:
// a vice
// mark in prose, and the plural: two vice
// marks, and the first-word case: the transport
// adapters here.

// The halves are separated by a blank comment line, so they are not adjacent.
// a vice
//
// mark want "mark"

// An avoid word at a line end with an unrelated word after it.
// a mark want "mark"
// of respect.

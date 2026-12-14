package fixture

var user int     // 3dl:allow user -- passport API field, not ours to rename
var users int    // 3dl:allow users -- plural form named in the allow
func User()      {} // 3dl:allow users -- an allow names any trivial variant
type UserID int  // 3dl:allow user // want "User"
var UserName int // 3dl:allow mark -- names another word // want "User"
var box int      /* 3dl:allow box -- block comment closer is trimmed */

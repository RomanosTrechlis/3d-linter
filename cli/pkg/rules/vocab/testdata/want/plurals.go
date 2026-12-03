package fixture

var user User       // want "user" "User"
var users []User    // want "users" "User"
var categories int  // want "categories"
var category int    // want "category"
var boxes int       // want "boxes"
var times int       // "es" only after sibilants, so tim never becomes times
var news Bulletin   // want "news"
var newItem Item    // avoid "news" is never singularized, so "new" passes
var userss int      // only trivial plurals, nothing fancier
var practitioner ok // the canonical term itself

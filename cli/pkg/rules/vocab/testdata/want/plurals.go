package fixture

var user User       // a referenced type is not a Finding (F8). want "user"
var users []User    // want "users"
type User int       // want "User"
type Users []User   // want "Users"
var categories int  // want "categories"
var category int    // want "category"
var boxes int       // want "boxes"
var times int       // "es" only after sibilants, so tim never becomes times
var news Bulletin   // want "news"
var newItem Item    // avoid "news" is never singularized, so "new" passes
var userss int      // only trivial plurals, nothing fancier
var practitioner ok // the canonical term itself

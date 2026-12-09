const t = `a user
${user} and user
last user` + user; // want "user"

// run `tsc with no closing tick: this comment opens no string
const user = 1; // want "user"

const u = 'http://host' + `user
user`;
const tail = user; // want "user"

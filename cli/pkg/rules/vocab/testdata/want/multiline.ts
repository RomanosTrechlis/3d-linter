const t = `a user
${user} and user
last user`; // a user after the tick. want "user"

// run `tsc with no closing tick: this comment opens no string
const user = 1; // want "user"

const u = 'http://host' + `user
user`;
let user = 2; // want "user"

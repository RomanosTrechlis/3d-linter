greeting = "hello user"
label = 'user'
raw = `user`
escaped = "a \"user\" here"
user = mixed + "user"  # want "user"
# the practitioner's user profile  want "user"
# but a quote after a space opens a string: 'user'
users = f(x) or "users"  # want "users"

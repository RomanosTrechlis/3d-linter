greeting = "hello user"
label = 'user'
raw = `user`
escaped = "a \"user\" here"
mixed = user + "user"  # want "user"
# the practitioner's user profile  want "user"
# but a quote after a space opens a string: 'user'
x = f(users) or "users"  # want "users"
